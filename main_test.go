package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFrontendMetadata(t *testing.T) {
	const publicURL = "https://example.com/tools/numerology/"
	const canonical = `<link rel="canonical" href="` + publicURL + `" />`
	const ogURL = `<meta property="og:url" content="` + publicURL + `" />`
	const ogImage = `<meta property="og:image" content="` + publicURL + `share.png" />`
	const card = `<meta name="twitter:card" content="summary_large_image" />`

	for _, base := range []string{"", publicURL, strings.TrimSuffix(publicURL, "/")} {
		page, err := frontend(base)
		if err != nil {
			t.Fatalf("frontend(%q): %v", base, err)
		}

		for _, path := range []string{"/", "/?target=23&digits=123456"} {
			w := httptest.NewRecorder()
			page.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
			if w.Code != http.StatusOK {
				t.Fatalf("frontend(%q) GET %s: status %d", base, path, w.Code)
			}
			body := w.Body.String()
			for _, tag := range []string{`<meta name="description"`, `<meta property="og:title"`} {
				if !strings.Contains(body, tag) {
					t.Errorf("frontend(%q) GET %s: missing %s", base, path, tag)
				}
			}
			for _, tag := range []string{canonical, ogURL, ogImage, card} {
				if strings.Contains(body, tag) != (base != "") {
					t.Errorf("frontend(%q) GET %s: unexpected presence of %s", base, path, tag)
				}
			}
			if base == "" && (strings.Contains(body, `rel="canonical"`) || strings.Contains(body, `property="og:url"`) || strings.Contains(body, `property="og:image"`)) {
				t.Errorf("frontend(%q) GET %s: URL-dependent metadata", base, path)
			}
		}
	}
}

func TestFrontendRejectsInvalidPublicURL(t *testing.T) {
	for _, base := range []string{
		"/tools/numerology/",
		"https:///tools/numerology/",
		"ftp://example.com/",
		"https://user@example.com/",
		"https://example.com/?target=23",
		"https://example.com/#proof",
	} {
		if _, err := frontend(base); err == nil {
			t.Errorf("frontend(%q) accepted an invalid public URL", base)
		}
	}
}

func TestFilterDigits(t *testing.T) {
	tests := []struct {
		input   string
		letters bool
		want    []int
	}{
		{"123", false, []int{1, 2, 3}},
		{"abc123def", false, []int{1, 2, 3}},
		{"1a2b3c", false, []int{1, 2, 3}},
		{"", false, []int(nil)},
		{"abc", false, []int(nil)},
		{"000", false, []int{0, 0, 0}},
		{"12-34", false, []int{1, 2, 3, 4}},
		{"(123)", false, []int{1, 2, 3}},
		{"abc", true, []int{1, 2, 3}},
		{"IJRSZ", true, []int{9, 1, 9, 1, 8}},
		{"Max 23!", true, []int{4, 1, 6, 2, 3}},
		{"é-ß", true, []int(nil)},
	}

	for _, tt := range tests {
		got := filterDigits(tt.input, tt.letters)
		if len(got) != len(tt.want) {
			t.Errorf("filterDigits(%q) = %v, want %v", tt.input, got, tt.want)
			continue
		}
		for i := range got {
			if got[i] != tt.want[i] {
				t.Errorf("filterDigits(%q) = %v, want %v", tt.input, got, tt.want)
				break
			}
		}
	}
}

func TestHandler(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		wantStatus int
		wantBody   bool
	}{
		{"valid input finds solution", "/api/23/2023", http.StatusOK, true},
		{"valid input finds solution with letters", "/api/23/abc2def0ghi2jkl3", http.StatusOK, true},
		{"impossible input", "/api/23/19", http.StatusNotFound, false},
		{"empty path", "/api", http.StatusNotFound, false},
		{"invalid target", "/api/abc/123", http.StatusBadRequest, false},
		{"direct 23", "/api/23/23", http.StatusOK, true},
		{"complex input", "/api/23/123456", http.StatusOK, true},
		{"different target", "/api/42/123456", http.StatusOK, true},
		{"target 10", "/api/10/19", http.StatusOK, true},
		{"query string", "/api?target=23&digits=2023", http.StatusOK, true},
		{"query string invalid target", "/api?target=abc", http.StatusBadRequest, false},
		{"query string impossible", "/api?target=23&digits=19", http.StatusNotFound, false},
		{"query string missing target", "/api", http.StatusNotFound, false},
		{"too many digits", "/api/23/1234567890123", http.StatusBadRequest, false},
		{"max digits accepted", "/api/12/111111111111", http.StatusOK, true},
		{"tz with default date", "/api/23?tz=Europe/Paris", http.StatusOK, true},
		{"tz query string", "/api?target=23&tz=America/Los_Angeles", http.StatusOK, true},
		{"invalid tz", "/api/23?tz=Not/AZone", http.StatusBadRequest, false},
		{"tz path traversal", "/api/23?tz=../../etc/passwd", http.StatusBadRequest, false},
		{"extended solves what flat cannot", "/api/23/334?extended=1", http.StatusOK, true},
		{"flat cannot solve", "/api/23/334", http.StatusNotFound, false},
		{"extended false", "/api/23/334?extended=false", http.StatusNotFound, false},
		{"invalid extended", "/api/23/334?extended=maybe", http.StatusBadRequest, false},
		{"ops with a power", "/api/23/334?ops=%2B-*/%5E", http.StatusOK, true},
		{"ops with an unescaped plus", "/api/23/334?ops=+-^", http.StatusOK, true},
		{"ops without the needed operator", "/api/23/334?ops=%2B*^", http.StatusNotFound, false},
		{"invalid ops", "/api/23/334?ops=x", http.StatusBadRequest, false},
		{"extended without parens", "/api/23/334?extended=1&parens=0", http.StatusOK, true},
		{"parens without a power", "/api/23/334?parens=1", http.StatusNotFound, false},
		{"invalid parens", "/api/23/334?parens=maybe", http.StatusBadRequest, false},
		{"rearranged by default", "/api/91/19", http.StatusOK, true},
		{"rearrange off keeps the order", "/api/91/19?rearrange=0", http.StatusNotFound, false},
		{"invalid rearrange", "/api/91/19?rearrange=maybe", http.StatusBadRequest, false},
		{"letters ignored by default", "/api/23/maxence", http.StatusNotFound, false},
		{"letters counted", "/api/23/maxence?letters=1", http.StatusOK, true},
		{"invalid letters", "/api/23/maxence?letters=maybe", http.StatusBadRequest, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", tt.path, nil)
			w := httptest.NewRecorder()

			handler(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("handler(%s) status = %d, want %d", tt.path, w.Code, tt.wantStatus)
			}
			if tt.wantBody && w.Body.Len() == 0 {
				t.Errorf("handler(%s) expected body but got empty", tt.path)
			}
		})
	}
}

func TestHandlerResponseContent(t *testing.T) {
	req := httptest.NewRequest("GET", "/api/23/23", nil)
	w := httptest.NewRecorder()

	handler(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}

	contentType := w.Header().Get("Content-Type")
	if contentType != "text/plain" {
		t.Errorf("expected Content-Type text/plain, got %s", contentType)
	}

	body := w.Body.String()
	if body != "23" {
		t.Errorf("expected body '23', got '%s'", body)
	}
}

func TestHandlerJSONDigits(t *testing.T) {
	req := httptest.NewRequest("GET", "/api/23/Maxence?letters=1&format=json", nil)
	w := httptest.NewRecorder()

	handler(w, req)

	var got jsonResponse
	if err := json.NewDecoder(w.Body).Decode(&got); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if got.Input != "Maxence" || got.Digits != "4165535" {
		t.Errorf("input, digits = %q, %q, want %q, %q", got.Input, got.Digits, "Maxence", "4165535")
	}
}

func TestHandlerExpressionValidity(t *testing.T) {
	paths := []string{"/api/23/123456", "/api/23/2023", "/api/23/110615", "/api/23/987654"}

	for _, path := range paths {
		req := httptest.NewRequest("GET", path, nil)
		w := httptest.NewRecorder()

		handler(w, req)

		if w.Code == http.StatusOK {
			expr := w.Body.String()
			if !isValidExpression(expr) {
				t.Errorf("handler(%s) returned invalid expression: %s", path, expr)
			}
		}
	}
}

func TestHandlerDefaultDate(t *testing.T) {
	for _, path := range []string{"/api/23", "/api?target=23"} {
		req := httptest.NewRequest("GET", path, nil)
		w := httptest.NewRecorder()

		handler(w, req)

		expectedDate := time.Now().Format("02012006")
		if w.Code == http.StatusNotFound {
			t.Logf("No solution found for today's date: %s (path %s)", expectedDate, path)
		} else if w.Code != http.StatusOK {
			t.Errorf("handler(%s) unexpected status = %d", path, w.Code)
		}
	}
}

func TestHandlerTimezoneDate(t *testing.T) {
	for _, tz := range []string{"Pacific/Kiritimati", "Pacific/Pago_Pago"} {
		loc, err := time.LoadLocation(tz)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("GET", "/api/23?format=json&tz="+tz, nil)
		w := httptest.NewRecorder()

		handler(w, req)

		if w.Code == http.StatusNotFound {
			continue
		}
		var resp jsonResponse
		if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
			t.Fatalf("tz=%s: %v", tz, err)
		}
		if want := time.Now().In(loc).Format("02012006"); resp.Input != want {
			t.Errorf("tz=%s: input = %s, want %s", tz, resp.Input, want)
		}
	}
}

func TestSecondsUntilMidnight(t *testing.T) {
	for _, tz := range []string{"UTC", "Pacific/Kiritimati", "Pacific/Pago_Pago"} {
		loc, err := time.LoadLocation(tz)
		if err != nil {
			t.Fatal(err)
		}
		got := secondsUntilMidnight(loc)
		now := time.Now().In(loc)
		elapsed := now.Hour()*3600 + now.Minute()*60 + now.Second()
		if diff := got - (86400 - elapsed); diff < -2 || diff > 2 {
			t.Errorf("tz=%s: secondsUntilMidnight = %d, want ~%d", tz, got, 86400-elapsed)
		}
	}
}

func isValidExpression(expr string) bool {
	if len(expr) == 0 {
		return false
	}
	hasDigit := false
	for _, c := range expr {
		if c >= '0' && c <= '9' {
			hasDigit = true
		} else if c != '+' && c != '-' && c != '*' && c != '/' {
			return false
		}
	}
	return hasDigit
}

func TestHandlerTimeout(t *testing.T) {
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	req := httptest.NewRequest("GET", "/api/-999999999/12345678", nil).WithContext(ctx)
	w := httptest.NewRecorder()

	handler(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want %d", w.Code, http.StatusServiceUnavailable)
	}
}
