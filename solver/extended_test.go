package solver

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func TestPower(t *testing.T) {
	tests := []struct {
		base, exp int
		want      int
		wantOk    bool
	}{
		{2, 10, 1024, true},
		{3, 0, 1, true},
		{0, 5, 0, true},
		{0, 0, 0, false},
		{2, -1, 0, false},
		{-2, 3, -8, true},
		{-1, 1 << 40, 1, true},
		{-1, 1<<40 + 1, -1, true},
		{1, 1 << 40, 1, true},
		{2, 41, 0, false},
		{1 << 32, 2, 0, false},
		{1 << 20, 2, 1 << 40, true},
	}
	for _, tt := range tests {
		got, ok := power(tt.base, tt.exp)
		if ok != tt.wantOk || ok && got != tt.want {
			t.Errorf("power(%d, %d) = %d, %v, want %d, %v", tt.base, tt.exp, got, ok, tt.want, tt.wantOk)
		}
	}
}

func TestApplyExtendedBoundsValues(t *testing.T) {
	if _, ok := applyExtended(valueLimit, '*', 2); ok {
		t.Error("product above the value limit accepted")
	}
	if _, ok := applyExtended(valueLimit, '+', 1); ok {
		t.Error("sum above the value limit accepted")
	}
	if got, ok := applyExtended(7, '/', 2); ok {
		t.Errorf("inexact division accepted: %d", got)
	}
}

func TestNeedsParens(t *testing.T) {
	tests := []struct {
		parent, child byte
		left, right   bool
	}{
		{'*', '+', true, true},
		{'-', '+', false, true},
		{'-', '-', false, true},
		{'+', '-', false, false},
		{'/', '*', false, true},
		{'*', '/', false, false},
		{'^', '^', true, false},
		{'^', '*', true, true},
		{'+', '^', false, false},
		{'*', 0, false, false},
	}
	for _, tt := range tests {
		if got := leftNeedsParens(tt.parent, tt.child); got != tt.left {
			t.Errorf("leftNeedsParens(%c, %c) = %v, want %v", tt.parent, tt.child, got, tt.left)
		}
		if got := rightNeedsParens(tt.parent, tt.child); got != tt.right {
			t.Errorf("rightNeedsParens(%c, %c) = %v, want %v", tt.parent, tt.child, got, tt.right)
		}
	}
}

func TestSolveExtended(t *testing.T) {
	tests := []struct {
		digits []int
		target int
		want   string
	}{
		{[]int{3, 3, 4}, 23, "3^3-4"},
		{[]int{0, 2, 2, 2}, 23, "2^0+22"},
		{[]int{9, 9, 9, 9, 9, 9}, 1, "99^(99-99)"},
		{[]int{1, 6, 1, 2, 2, 0, 2, 6}, 23, "10+12+26/26"},
	}
	for _, tt := range tests {
		got, ok, err := SolveExtended(context.Background(), tt.digits, tt.target)
		if !ok || err != nil {
			t.Fatalf("SolveExtended(%v, %d): ok=%v err=%v", tt.digits, tt.target, ok, err)
		}
		if got != tt.want {
			t.Errorf("SolveExtended(%v, %d) = %s, want %s", tt.digits, tt.target, got, tt.want)
		}
	}
}

func TestSolveExtendedAnswersAreValidAndNeverWorse(t *testing.T) {
	inputs := [][]int{
		{1, 2, 3, 4, 5, 6},
		{3, 1, 1, 2, 2, 0, 2, 6},
		{7, 7, 7, 7, 7, 7, 7, 7},
		{9, 9, 9, 9, 9, 9},
		{0, 3, 8, 9},
		{2, 9, 0, 2, 2, 0, 2, 4},
	}
	for _, digits := range inputs {
		for _, target := range []int{7, 23, 100} {
			flat, flatOk, _ := Solve(context.Background(), digits, target)
			ext, extOk, err := SolveExtended(context.Background(), digits, target)
			if err != nil {
				t.Fatalf("SolveExtended(%v, %d): %v", digits, target, err)
			}
			if flatOk && !extOk {
				t.Errorf("SolveExtended(%v, %d) found nothing, flat found %s", digits, target, flat)
				continue
			}
			if !extOk {
				continue
			}
			if got, ok := evalExtended(ext); !ok || got != target {
				t.Errorf("SolveExtended(%v, %d) = %s evaluates to %d, %v", digits, target, ext, got, ok)
			}
			if used := sortedDigits(ext); !reflect.DeepEqual(used, sortedInts(digits)) {
				t.Errorf("SolveExtended(%v, %d) = %s uses digits %v", digits, target, ext, used)
			}
			if flatOk && countOps(ext) > countOps(flat) {
				t.Errorf("SolveExtended(%v, %d) = %s has more operators than flat %s", digits, target, ext, flat)
			}
		}
	}
}

func TestSolveExtendedIsDeterministic(t *testing.T) {
	digits := []int{9, 8, 7, 6, 5, 4, 3, 2, 1, 0, 1, 2}
	first, ok, _ := SolveExtended(context.Background(), digits, 23)
	if !ok {
		t.Fatal("expected a solution")
	}
	if got, _, _ := SolveExtended(context.Background(), digits, 23); got != first {
		t.Fatalf("SolveExtended returned %s then %s", first, got)
	}
}

func TestSolveExtendedUnsolvable(t *testing.T) {
	if got, ok, err := SolveExtended(context.Background(), []int{1, 9}, 23); ok || err != nil {
		t.Errorf("SolveExtended([1 9], 23) = %s, %v, %v", got, ok, err)
	}
}

func TestValidOperators(t *testing.T) {
	for ops, want := range map[string]bool{"": false, "+": true, "+-*/^": true, "^^": true, "x": false, "+ ": false} {
		if got := ValidOperators(ops); got != want {
			t.Errorf("ValidOperators(%q) = %v, want %v", ops, got, want)
		}
	}
	if _, _, err := SolveWith(context.Background(), []int{2, 3}, 5, Options{Operators: "%"}); err == nil {
		t.Error("SolveWith accepted invalid operators")
	}
}

func TestSolveWith(t *testing.T) {
	tests := []struct {
		digits []int
		target int
		opts   Options
		want   string
	}{
		{[]int{2, 3, 4}, 24, Options{Operators: "*"}, "2*3*4"},
		{[]int{2, 3}, 9, Options{Operators: "^"}, "3^2"},
		{[]int{2, 3}, 9, Options{Operators: "^", Parens: true}, "3^2"},
		{[]int{2, 3, 2}, 512, Options{Operators: "^", KeepOrder: true}, "2^3^2"},
		{[]int{2, 3, 2}, 64, Options{Operators: "^", KeepOrder: true, Parens: true}, "(2^3)^2"},
		{[]int{1, 9}, 91, Options{}, "91"},
		{[]int{3, 3, 4}, 23, Options{Operators: "-^"}, "3^3-4"},
	}
	for _, tt := range tests {
		got, ok, err := SolveWith(context.Background(), tt.digits, tt.target, tt.opts)
		if !ok || err != nil {
			t.Errorf("SolveWith(%v, %d, %+v): ok=%v err=%v", tt.digits, tt.target, tt.opts, ok, err)
			continue
		}
		if got != tt.want {
			t.Errorf("SolveWith(%v, %d, %+v) = %s, want %s", tt.digits, tt.target, tt.opts, got, tt.want)
		}
	}
}

func TestSolveWithUnsolvable(t *testing.T) {
	tests := []struct {
		digits []int
		target int
		opts   Options
	}{
		{[]int{1, 9}, 91, Options{KeepOrder: true}},
		{[]int{2, 3}, 9, Options{Operators: "^", KeepOrder: true}},
		{[]int{2, 3}, 9, Options{Operators: "^", KeepOrder: true, Parens: true}},
		{[]int{3, 3, 4}, 23, Options{Operators: "+*^"}},
	}
	for _, tt := range tests {
		if got, ok, err := SolveWith(context.Background(), tt.digits, tt.target, tt.opts); ok || err != nil {
			t.Errorf("SolveWith(%v, %d, %+v) = %s, %v, %v", tt.digits, tt.target, tt.opts, got, ok, err)
		}
	}
}

func TestSolveWithRespectsOptions(t *testing.T) {
	inputs := [][]int{
		{1, 2, 3, 4, 5, 6},
		{3, 1, 1, 2, 2, 0, 2, 6},
		{9, 9, 9, 9, 9, 9},
		{0, 3, 8, 9},
		{2, 9, 0, 2, 2, 0, 2, 4},
	}
	optionSets := []Options{
		{Operators: "+-"},
		{Operators: "*/"},
		{Operators: "+-*/^"},
		{Operators: "+-*/", Parens: true},
		{KeepOrder: true},
		{Operators: "+-*/^", KeepOrder: true},
		{Operators: "+-*/^", Parens: true, KeepOrder: true},
	}
	for _, digits := range inputs {
		for _, opts := range optionSets {
			for _, target := range []int{7, 23, 100} {
				expr, ok, err := SolveWith(context.Background(), digits, target, opts)
				if err != nil {
					t.Fatalf("SolveWith(%v, %d, %+v): %v", digits, target, opts, err)
				}
				if !ok {
					continue
				}
				if got, valid := evalExtended(expr); !valid || got != target {
					t.Errorf("SolveWith(%v, %d, %+v) = %s evaluates to %d, %v", digits, target, opts, expr, got, valid)
				}
				allowed := canonicalOperators(opts.Operators)
				if opts.Parens {
					allowed += "()"
				}
				for _, c := range expr {
					if (c < '0' || c > '9') && !strings.ContainsRune(allowed, c) {
						t.Errorf("SolveWith(%v, %d, %+v) = %s uses %c", digits, target, opts, expr, c)
					}
				}
				if opts.KeepOrder && !reflect.DeepEqual(digitsIn(expr), digits) {
					t.Errorf("SolveWith(%v, %d, %+v) = %s reorders the digits", digits, target, opts, expr)
				}
				if used := sortedDigits(expr); !reflect.DeepEqual(used, sortedInts(digits)) {
					t.Errorf("SolveWith(%v, %d, %+v) = %s uses digits %v", digits, target, opts, expr, used)
				}
			}
		}
	}
}

func digitsIn(expr string) []int {
	var out []int
	for _, c := range expr {
		if c >= '0' && c <= '9' {
			out = append(out, int(c-'0'))
		}
	}
	return out
}

func countOps(expr string) int {
	return strings.Count(expr, "+") + strings.Count(expr, "-") + strings.Count(expr, "*") + strings.Count(expr, "/") + strings.Count(expr, "^")
}

type exprParser struct {
	s   string
	pos int
	ok  bool
}

func evalExtended(expr string) (int, bool) {
	p := &exprParser{s: expr, ok: true}
	v := p.sum()
	return v, p.ok && p.pos == len(p.s)
}

func (p *exprParser) peek() byte {
	if p.pos < len(p.s) {
		return p.s[p.pos]
	}
	return 0
}

func (p *exprParser) apply(a int, op byte, b int) int {
	v, ok := applyExtended(a, op, b)
	p.ok = p.ok && ok
	return v
}

func (p *exprParser) sum() int {
	v := p.product()
	for op := p.peek(); op == '+' || op == '-'; op = p.peek() {
		p.pos++
		v = p.apply(v, op, p.product())
	}
	return v
}

func (p *exprParser) product() int {
	v := p.pow()
	for op := p.peek(); op == '*' || op == '/'; op = p.peek() {
		p.pos++
		v = p.apply(v, op, p.pow())
	}
	return v
}

func (p *exprParser) pow() int {
	v := p.atom()
	if p.peek() == '^' {
		p.pos++
		v = p.apply(v, '^', p.pow())
	}
	return v
}

func (p *exprParser) atom() int {
	if p.peek() == '(' {
		p.pos++
		v := p.sum()
		if p.peek() != ')' {
			p.ok = false
		}
		p.pos++
		return v
	}
	start := p.pos
	for p.pos < len(p.s) && p.s[p.pos] >= '0' && p.s[p.pos] <= '9' {
		p.pos++
	}
	if start == p.pos {
		p.ok = false
		return 0
	}
	v := 0
	for _, c := range p.s[start:p.pos] {
		v = v*10 + int(c-'0')
	}
	return v
}
