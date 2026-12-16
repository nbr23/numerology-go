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
