package solver

import (
	"context"
	"errors"
	"reflect"
	"runtime"
	"sort"
	"testing"
	"time"
)

func TestDigitsToNumber(t *testing.T) {
	tests := []struct {
		digits []int
		want   int
	}{
		{[]int{1}, 1},
		{[]int{1, 2}, 12},
		{[]int{1, 2, 3}, 123},
		{[]int{0}, 0},
		{[]int{0, 1}, 1},
		{[]int{0, 0, 5}, 5},
		{[]int{9, 9, 9}, 999},
		{[]int{}, 0},
	}

	for _, tt := range tests {
		got := digitsToNumber(tt.digits)
		if got != tt.want {
			t.Errorf("digitsToNumber(%v) = %d, want %d", tt.digits, got, tt.want)
		}
	}
}

func TestReverse(t *testing.T) {
	tests := []struct {
		input []int
		want  []int
	}{
		{[]int{1, 2, 3}, []int{3, 2, 1}},
		{[]int{1, 2}, []int{2, 1}},
		{[]int{1}, []int{1}},
		{[]int{}, []int{}},
		{[]int{1, 2, 3, 4, 5}, []int{5, 4, 3, 2, 1}},
	}

	for _, tt := range tests {
		input := make([]int, len(tt.input))
		copy(input, tt.input)
		reverse(input)
		if !reflect.DeepEqual(input, tt.want) {
			t.Errorf("reverse(%v) = %v, want %v", tt.input, input, tt.want)
		}
	}
}

func TestNextPermutation(t *testing.T) {
	nums := []int{1, 2, 3}
	expected := [][]int{
		{1, 3, 2},
		{2, 1, 3},
		{2, 3, 1},
		{3, 1, 2},
		{3, 2, 1},
	}

	for i, want := range expected {
		if !nextPermutation(nums) {
			t.Errorf("nextPermutation returned false at iteration %d", i)
		}
		if !reflect.DeepEqual(nums, want) {
			t.Errorf("iteration %d: got %v, want %v", i, nums, want)
		}
	}

	if nextPermutation(nums) {
		t.Error("nextPermutation should return false after last permutation")
	}
}

func TestNextPermutationWithDuplicates(t *testing.T) {
	nums := []int{1, 1, 2}
	count := 1
	for nextPermutation(nums) {
		count++
	}
	if count != 3 {
		t.Errorf("expected 3 permutations of [1,1,2], got %d", count)
	}
}

func TestPermutationCount(t *testing.T) {
	digits := []int{1, 2, 3, 4}
	sort.Ints(digits)
	count := 1
	perm := make([]int, len(digits))
	copy(perm, digits)
	for nextPermutation(perm) {
		count++
	}
	if count != 24 {
		t.Errorf("expected 24 permutations of 4 distinct digits, got %d", count)
	}
}

func TestEvaluate(t *testing.T) {
	tests := []struct {
		numbers []int
		ops     string
		want    int
		wantOk  bool
	}{
		{[]int{1, 2, 3}, "++", 6, true},
		{[]int{1, 2, 3}, "+*", 7, true},
		{[]int{1, 2, 3}, "*+", 5, true},
		{[]int{1, 2, 3}, "**", 6, true},
		{[]int{2, 3, 4}, "+*", 14, true},
		{[]int{2, 3, 4}, "*+", 10, true},
		{[]int{10, 2, 3}, "-*", 4, true},
		{[]int{10, 2, 3}, "/-", 2, true},
		{[]int{1, 2, 3, 4}, "+*-", 3, true},
		{[]int{1, 2, 3, 4, 5, 6}, "***+-", 23, true},
		{[]int{10, 0}, "/", 0, false},
		{[]int{10, 3}, "/", 0, false},
		{[]int{20, 6, 3, 2}, "-/*", 16, true},
		{[]int{1, 12, 3, 2}, "-/*", -7, true},
	}

	for _, tt := range tests {
		got, ok := evaluate(tt.numbers, []byte(tt.ops))
		if ok != tt.wantOk {
			t.Errorf("evaluate(%v, %s) ok = %v, want %v", tt.numbers, tt.ops, ok, tt.wantOk)
		}
		if ok && got != tt.want {
			t.Errorf("evaluate(%v, %s) = %d, want %d", tt.numbers, tt.ops, got, tt.want)
		}
		if pgot, pok := evaluateWithPowers(tt.numbers, []byte(tt.ops)); pok != ok || pgot != got {
			t.Errorf("evaluateWithPowers(%v, %s) = %d, %v, want %d, %v", tt.numbers, tt.ops, pgot, pok, got, ok)
		}
	}
}

func TestEvaluateWithPowers(t *testing.T) {
	tests := []struct {
		numbers []int
		ops     string
		want    int
		wantOk  bool
	}{
		{[]int{2, 3, 2}, "^^", 512, true},
		{[]int{2, 3, 4}, "^+", 12, true},
		{[]int{2, 3, 4}, "*^", 162, true},
		{[]int{2, 3, 2}, "^*", 16, true},
		{[]int{10, 2, 3}, "-^", 2, true},
		{[]int{64, 2, 3}, "/^", 8, true},
		{[]int{5}, "", 5, true},
		{[]int{0, 0}, "^", 0, false},
		{[]int{2, 99}, "^", 0, false},
		{[]int{99, 9, 9}, "^*", 0, false},
	}

	for _, tt := range tests {
		got, ok := evaluateWithPowers(tt.numbers, []byte(tt.ops))
		if ok != tt.wantOk {
			t.Errorf("evaluateWithPowers(%v, %s) ok = %v, want %v", tt.numbers, tt.ops, ok, tt.wantOk)
		}
		if ok && got != tt.want {
			t.Errorf("evaluateWithPowers(%v, %s) = %d, want %d", tt.numbers, tt.ops, got, tt.want)
		}
	}
}

func TestFormatFlat(t *testing.T) {
	tests := []struct {
		numbers []int
		ops     string
		want    string
	}{
		{[]int{1, 2, 3}, "+-", "1+2-3"},
		{[]int{10, 20}, "*", "10*20"},
		{[]int{5}, "", "5"},
		{[]int{1, 2, 3, 4}, "+*/", "1+2*3/4"},
	}

	for _, tt := range tests {
		got := formatFlat(tt.numbers, []byte(tt.ops))
		if got != tt.want {
			t.Errorf("formatFlat(%v, %s) = %s, want %s", tt.numbers, tt.ops, got, tt.want)
		}
	}
}

func TestSolve(t *testing.T) {
	tests := []struct {
		name   string
		digits []int
		target int
		wantOk bool
	}{
		{"simple sum", []int{2, 0, 3}, 23, true},
		{"needs permutation", []int{3, 2, 0}, 23, true},
		{"direct number", []int{2, 3}, 23, true},
		{"complex", []int{1, 2, 3, 4, 5, 6}, 23, true},
		{"impossible", []int{1, 9}, 23, false},
		{"zeros", []int{0, 0, 2, 3}, 23, true},
		{"all same", []int{1, 1, 1, 1}, 23, false},
		{"date format", []int{1, 1, 0, 6, 1, 5}, 23, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, ok, _ := Solve(context.Background(), tt.digits, tt.target)
			if ok != tt.wantOk {
				t.Errorf("Solve(%v, %d) ok = %v, want %v", tt.digits, tt.target, ok, tt.wantOk)
			}
			if ok {
				verified := verifyExpression(result, tt.target)
				if !verified {
					t.Errorf("Solve(%v, %d) = %s does not evaluate to %d", tt.digits, tt.target, result, tt.target)
				}
			}
		})
	}
}

func TestSolveEmptyInput(t *testing.T) {
	_, ok, _ := Solve(context.Background(), []int{}, 23)
	if ok {
		t.Error("Solve with empty input should return false")
	}
}

func TestSolveSingleDigit(t *testing.T) {
	_, ok, _ := Solve(context.Background(), []int{5}, 23)
	if ok {
		t.Error("Solve([5], 23) should return false")
	}

	result, ok, _ := Solve(context.Background(), []int{2, 3}, 23)
	if !ok {
		t.Error("Solve([2,3], 23) should find 23")
	}
	if result != "23" {
		t.Errorf("expected '23', got '%s'", result)
	}
}

func TestSolveVerifyStandardPrecedence(t *testing.T) {
	result, ok, _ := Solve(context.Background(), []int{1, 2, 3, 4, 5, 6}, 23)
	if !ok {
		t.Fatal("expected solution for 123456")
	}

	if !verifyExpression(result, 23) {
		t.Errorf("expression %s does not evaluate to 23 with standard precedence", result)
	}
}

func verifyExpression(expr string, target int) bool {
	nums, ops := parseExpression(expr)
	if len(nums) == 0 {
		return false
	}
	if len(ops) == 0 {
		return nums[0] == target
	}
	result, ok := evaluate(nums, ops)
	return ok && result == target
}

func parseExpression(expr string) ([]int, []byte) {
	var nums []int
	var ops []byte
	currentNum := 0
	hasNum := false

	for _, c := range expr {
		if c >= '0' && c <= '9' {
			currentNum = currentNum*10 + int(c-'0')
			hasNum = true
		} else if c == '+' || c == '-' || c == '*' || c == '/' {
			if hasNum {
				nums = append(nums, currentNum)
				currentNum = 0
				hasNum = false
			}
			ops = append(ops, byte(c))
		}
	}
	if hasNum {
		nums = append(nums, currentNum)
	}
	return nums, ops
}

func TestSolveDoesNotLeakGoroutines(t *testing.T) {
	before := runtime.NumGoroutine()
	for range 50 {
		if _, ok, _ := Solve(context.Background(), []int{1, 2, 3, 4, 5, 6}, 23); !ok {
			t.Fatal("expected solution for 123456")
		}
	}
	if after := runtime.NumGoroutine(); after > before {
		t.Errorf("goroutines grew from %d to %d", before, after)
	}
}

func TestSolveDoesNotMutateInput(t *testing.T) {
	digits := []int{3, 2, 0}
	Solve(context.Background(), digits, 23)
	if !reflect.DeepEqual(digits, []int{3, 2, 0}) {
		t.Errorf("input mutated to %v", digits)
	}
}

func TestSolveTooManyDigits(t *testing.T) {
	digits := make([]int, MaxDigits+1)
	if _, ok, err := Solve(context.Background(), digits, 0); ok || err == nil {
		t.Errorf("expected error for %d digits, got ok=%v err=%v", len(digits), ok, err)
	}
}

func TestSolveHonorsDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, ok, err := Solve(ctx, []int{1, 2, 3, 4, 5, 6, 7, 8}, -999999999)
	if ok || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("expected deadline exceeded, got ok=%v err=%v", ok, err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("solve returned after %v, expected prompt cancellation", elapsed)
	}
}

func TestSolveCancelledWithinSingleGrouping(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s := &search{
		ctx:     ctx,
		target:  -999999999,
		flatOps: operators,
		numbers: []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 1, 2, 3},
		ops:     make([]byte, 0, 12),
		opIdx:   make([]int, 12),
	}
	if s.tryOps() || !errors.Is(s.err, context.Canceled) {
		t.Errorf("expected context.Canceled, got %v", s.err)
	}
}

func TestSolvePrefersFewestOperators(t *testing.T) {
	tests := []struct {
		digits []int
		target int
		want   string
	}{
		{[]int{1, 2, 3, 4, 5, 6}, 23, "12-35+46"},
		{[]int{3, 2}, 23, "23"},
		{[]int{2, 0, 3}, 23, "0+23"},
		{[]int{3, 1, 1, 2, 2, 0, 2, 6}, 23, "12-20-31+62"},
		{[]int{1, 2, 3, 4}, 127, "123+4"},
		{[]int{5, 0, 0, 1}, 501, "0+501"},
		{[]int{1, 2, 3, 4}, 1234, "1234"},
	}
	for _, tt := range tests {
		got, ok, err := Solve(context.Background(), tt.digits, tt.target)
		if !ok || err != nil {
			t.Fatalf("Solve(%v, %d): ok=%v err=%v", tt.digits, tt.target, ok, err)
		}
		if got != tt.want {
			t.Errorf("Solve(%v, %d) = %s, want %s", tt.digits, tt.target, got, tt.want)
		}
	}
}

func TestSolveIsMinimalAndUsesEveryDigit(t *testing.T) {
	inputs := [][]int{
		{1, 6, 1, 2, 2, 0, 2, 6},
		{0, 1, 0, 1, 2, 0, 2, 7},
		{3, 1, 1, 2, 2, 0, 2, 6},
		{2, 9, 0, 2, 2, 0, 2, 4},
	}
	for _, digits := range inputs {
		got, ok, err := Solve(context.Background(), digits, 23)
		if !ok || err != nil {
			t.Fatalf("Solve(%v): ok=%v err=%v", digits, ok, err)
		}
		if !verifyExpression(got, 23) {
			t.Errorf("Solve(%v) = %s does not evaluate to 23", digits, got)
		}
		if used := sortedDigits(got); !reflect.DeepEqual(used, sortedInts(digits)) {
			t.Errorf("Solve(%v) = %s uses digits %v", digits, got, used)
		}
		nums, _ := parseExpression(got)
		if fewer := bruteForceHasLevel(digits, 23, len(nums)-1); fewer {
			t.Errorf("Solve(%v) = %s but a solution with fewer operators exists", digits, got)
		}
	}
}

func TestSolveNeverPrintsLeadingZeros(t *testing.T) {
	got, ok, _ := Solve(context.Background(), []int{0, 2, 3}, 23)
	if !ok {
		t.Fatal("expected a solution")
	}
	if used := sortedDigits(got); !reflect.DeepEqual(used, []int{0, 2, 3}) {
		t.Errorf("Solve([0 2 3]) = %s drops a digit", got)
	}
}

func TestSolveIsDeterministic(t *testing.T) {
	digits := []int{9, 8, 7, 6, 5, 4, 3, 2, 1, 0, 1, 2}
	first, ok, _ := Solve(context.Background(), digits, 23)
	if !ok {
		t.Fatal("expected a solution")
	}
	for range 3 {
		if got, _, _ := Solve(context.Background(), digits, 23); got != first {
			t.Fatalf("Solve returned %s then %s", first, got)
		}
	}
}

func sortedDigits(expr string) []int {
	var d []int
	for _, c := range expr {
		if c >= '0' && c <= '9' {
			d = append(d, int(c-'0'))
		}
	}
	sort.Ints(d)
	return d
}

func sortedInts(in []int) []int {
	out := append([]int(nil), in...)
	sort.Ints(out)
	return out
}

func bruteForceHasLevel(digits []int, target, maxOps int) bool {
	perm := sortedInts(digits)
	for {
		for parts := 1; parts <= maxOps; parts++ {
			s := &search{
				ctx:      context.Background(),
				target:   target,
				maxGroup: refinedMaxGroup,
				flatOps:  operators,
				numbers:  make([]int, 0, len(digits)),
				ops:      make([]byte, 0, len(digits)),
				opIdx:    make([]int, len(digits)),
			}
			s.groupings(perm, parts)
			if s.found {
				return true
			}
		}
		if !nextPermutation(perm) {
			return false
		}
	}
}
