package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode"

	"numerology/solver"
)

//go:embed static
var staticFS embed.FS

type outputFormat string

const (
	formatRaw  outputFormat = "raw"
	formatJSON outputFormat = "json"
	formatText outputFormat = "text"
)

const solveTimeout = 5 * time.Second

var solveSlots = make(chan struct{}, runtime.GOMAXPROCS(0))

type jsonResponse struct {
	Input      string `json:"input"`
	Digits     string `json:"digits"`
	Target     int    `json:"target"`
	Expression string `json:"expression"`
	Result     int    `json:"result"`
}

func main() {
	host := os.Getenv("HOST")
	if host == "" {
		host = "0.0.0.0"
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	corsOrigin := os.Getenv("CORS_ALLOWED_ORIGIN")

	http.Handle("/api", withCORS(corsOrigin, http.HandlerFunc(handler)))
	http.Handle("/api/", withCORS(corsOrigin, http.HandlerFunc(handler)))

	if os.Getenv("DISABLE_FRONTEND") == "" {
		page, err := frontend(os.Getenv("PUBLIC_BASE_URL"))
		if err != nil {
			log.Fatal(err)
		}
		http.Handle("/", page)
	}

	srv := &http.Server{
		Addr:              host + ":" + port,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      solveTimeout + 5*time.Second,
		IdleTimeout:       60 * time.Second,
	}
	fmt.Printf("Listening on %s\n", srv.Addr)
	log.Fatal(srv.ListenAndServe())
}

func frontend(publicBaseURL string) (http.Handler, error) {
	data := struct {
		CanonicalURL string
		ImageURL     string
	}{}
	if publicBaseURL != "" {
		base, err := url.Parse(publicBaseURL)
		if err != nil || base.Hostname() == "" ||
			(base.Scheme != "https" && base.Scheme != "http") ||
			base.User != nil || base.ForceQuery || base.RawQuery != "" || strings.Contains(publicBaseURL, "#") {
			return nil, errors.New("PUBLIC_BASE_URL must be an absolute HTTP(S) URL without credentials, a query, or a fragment")
		}
		data.CanonicalURL = strings.TrimSuffix(base.String(), "/") + "/"
		data.ImageURL = data.CanonicalURL + "share.png"
	}

	staticRoot, err := fs.Sub(staticFS, "static")
	if err != nil {
		return nil, err
	}
	index, err := template.ParseFS(staticRoot, "index.html")
	if err != nil {
		return nil, err
	}
	var page bytes.Buffer
	if err := index.Execute(&page, data); err != nil {
		return nil, err
	}

	files := http.FileServer(http.FS(staticRoot))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(page.Bytes()))
			return
		}
		files.ServeHTTP(w, r)
	}), nil
}

func withCORS(origin string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			if origin != "*" {
				w.Header().Set("Vary", "Origin")
			}
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func handler(w http.ResponseWriter, r *http.Request) {
	path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api"), "/")
	query := r.URL.Query()

	loc, err := parseLocation(query.Get("tz"))
	if err != nil {
		http.Error(w, "invalid tz", http.StatusBadRequest)
		return
	}
	opts, letters, err := parseOptions(query)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var target int
	var input string
	var userProvidedInput bool

	if path == "" {
		targetStr := query.Get("target")
		if targetStr == "" {
			http.NotFound(w, r)
			return
		}
		t, err := strconv.Atoi(targetStr)
		if err != nil {
			http.Error(w, "invalid target", http.StatusBadRequest)
			return
		}
		target = t
		if d := query.Get("digits"); d != "" {
			input = d
			userProvidedInput = true
		} else {
			input = time.Now().In(loc).Format("02012006")
		}
	} else {
		parts := strings.Split(path, "/")
		t, err := strconv.Atoi(parts[0])
		if err != nil {
			http.Error(w, "invalid target", http.StatusBadRequest)
			return
		}
		target = t
		if len(parts) > 1 && parts[1] != "" {
			input = parts[1]
			userProvidedInput = true
		} else {
			input = time.Now().In(loc).Format("02012006")
		}
	}

	digits := filterDigits(input, letters)
	if len(digits) == 0 {
		http.NotFound(w, r)
		return
	}

	if len(digits) > solver.MaxDigits {
		http.Error(w, fmt.Sprintf("too many digits (max %d)", solver.MaxDigits), http.StatusBadRequest)
		return
	}

	expression, found, err := solve(r.Context(), digits, target, opts)
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, solver.ErrSearchLimit) {
		http.Error(w, "search timed out", http.StatusServiceUnavailable)
		return
	}
	if err != nil {
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}

	writeResponse(w, parseFormat(query.Get("format")), input, digits, target, expression, userProvidedInput, loc)
}

func solve(ctx context.Context, digits []int, target int, opts solver.Options) (string, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, solveTimeout)
	defer cancel()

	select {
	case solveSlots <- struct{}{}:
		defer func() { <-solveSlots }()
	case <-ctx.Done():
		return "", false, ctx.Err()
	}

	return solver.SolveWith(ctx, digits, target, opts)
}

func parseOptions(query url.Values) (solver.Options, bool, error) {
	var opts solver.Options
	extended, err := boolParam(query, "extended", false)
	if err != nil {
		return opts, false, err
	}
	if opts.Parens, err = boolParam(query, "parens", extended); err != nil {
		return opts, false, err
	}
	rearrange, err := boolParam(query, "rearrange", true)
	if err != nil {
		return opts, false, err
	}
	opts.KeepOrder = !rearrange
	letters, err := boolParam(query, "letters", false)
	if err != nil {
		return opts, false, err
	}
	// Query decoding turns a literal "+" into a space, so ops=+- arrives as " -".
	opts.Operators = strings.ReplaceAll(query.Get("ops"), " ", "+")
	if opts.Operators == "" && extended {
		opts.Operators = "+-*/^"
	}
	if opts.Operators != "" && !solver.ValidOperators(opts.Operators) {
		return opts, false, errors.New("invalid ops")
	}
	return opts, letters, nil
}

func boolParam(query url.Values, name string, fallback bool) (bool, error) {
	s := query.Get(name)
	if s == "" {
		return fallback, nil
	}
	v, err := strconv.ParseBool(s)
	if err != nil {
		return false, errors.New("invalid " + name)
	}
	return v, nil
}

func parseFormat(s string) outputFormat {
	switch strings.ToLower(s) {
	case "json":
		return formatJSON
	case "text":
		return formatText
	default:
		return formatRaw
	}
}

func parseLocation(name string) (*time.Location, error) {
	if name == "" {
		return time.Local, nil
	}
	return time.LoadLocation(name)
}

func writeResponse(w http.ResponseWriter, format outputFormat, input string, digits []int, target int, expression string, userProvidedInput bool, loc *time.Location) {
	if userProvidedInput {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d", secondsUntilMidnight(loc)))
	}
	switch format {
	case formatJSON:
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(jsonResponse{
			Input:      input,
			Digits:     digitString(digits),
			Target:     target,
			Expression: expression,
			Result:     target,
		})
	case formatText:
		w.Header().Set("Content-Type", "text/plain")
		if userProvidedInput {
			fmt.Fprintf(w, "%s is %s, which equals %d", input, expression, target)
		} else {
			formatted := input[:2] + "/" + input[2:4] + "/" + input[4:]
			fmt.Fprintf(w, "Today is %s and %s = %d", formatted, expression, target)
		}
	default:
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprint(w, expression)
	}
}

func secondsUntilMidnight(loc *time.Location) int {
	now := time.Now().In(loc)
	tomorrow := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, loc)
	return int(tomorrow.Sub(now).Seconds())
}

func filterDigits(s string, letters bool) []int {
	var digits []int
	for _, c := range s {
		if c >= '0' && c <= '9' {
			digits = append(digits, int(c-'0'))
		} else if l := unicode.ToLower(c); letters && l >= 'a' && l <= 'z' {
			digits = append(digits, int(l-'a')%9+1)
		}
	}
	return digits
}

func digitString(digits []int) string {
	b := make([]byte, len(digits))
	for i, d := range digits {
		b[i] = byte('0' + d)
	}
	return string(b)
}
