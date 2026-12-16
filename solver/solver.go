package solver

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

const MaxDigits = 12

const ctxCheckInterval = 4096

// A count rather than a duration keeps the answer for a given input
// deterministic, which matters because responses are cached as immutable.
const refineBudget = 20_000_000

const unsolvedBudget = 40_000_000

const refinedMaxGroup = 2

const operators = "+-*/"

const extendedOperators = operators + "^"

var ErrSearchLimit = errors.New("search limit reached")

func formatFlat(numbers []int, ops []byte) string {
	var b strings.Builder
	b.WriteString(strconv.Itoa(numbers[0]))
	for i, op := range ops {
		b.WriteByte(op)
		b.WriteString(strconv.Itoa(numbers[i+1]))
	}
	return b.String()
}

func widestOf(numbers []int) int {
	w := 0
	for _, n := range numbers {
		w = max(w, len(strconv.Itoa(n)))
	}
	return w
}

type score struct {
	ops     int
	parens  int
	nonPlus int
	weight  int
}

func scoreOf(ops []byte) score {
	s := score{ops: len(ops)}
	for _, op := range ops {
		if op != '+' {
			s.nonPlus++
		}
		s.weight += opWeight(op)
	}
	return s
}

func opWeight(op byte) int {
	return strings.IndexByte(extendedOperators, op)
}

func (s score) less(o score) bool {
	if s.ops != o.ops {
		return s.ops < o.ops
	}
	if s.parens != o.parens {
		return s.parens < o.parens
	}
	if s.nonPlus != o.nonPlus {
		return s.nonPlus < o.nonPlus
	}
	return s.weight < o.weight
}

type search struct {
	ctx        context.Context
	target     int
	extended   bool
	maxGroup   int
	budget     int
	evals      int
	stopped    bool
	err        error
	found      bool
	bestExpr   string
	bestScore  score
	bestWidest int
	numbers    []int
	ops        []byte
	opIdx      []int
	seen       map[string]struct{}
	keyBuf     []byte
}

func Solve(ctx context.Context, digits []int, target int) (string, bool, error) {
	return solve(ctx, digits, target, false)
}

func SolveExtended(ctx context.Context, digits []int, target int) (string, bool, error) {
	return solve(ctx, digits, target, true)
}

func solve(ctx context.Context, digits []int, target int, extended bool) (string, bool, error) {
	if len(digits) > MaxDigits {
		return "", false, fmt.Errorf("too many digits: %d, max %d", len(digits), MaxDigits)
	}
	if len(digits) == 0 {
		return "", false, nil
	}
	sorted := make([]int, len(digits))
	copy(sorted, digits)
	sort.Ints(sorted)

	s := &search{
		ctx:     ctx,
		target:  target,
		numbers: make([]int, 0, len(digits)),
		ops:     make([]byte, 0, len(digits)),
		opIdx:   make([]int, len(digits)),
	}
	s.scanLevel(sorted, 0)
	if s.err != nil {
		return "", false, s.err
	}
	if s.found {
		s.refine(sorted)
	}
	if extended {
		s.extended = true
		s.stopped = false
		s.refine(sorted)
	}
	if s.found {
		return s.bestExpr, true, nil
	}
	if s.stopped {
		if err := ctx.Err(); err != nil {
			return "", false, err
		}
		return "", false, ErrSearchLimit
	}
	return "", false, nil
}

func (s *search) refine(sorted []int) {
	s.evals = 0
	s.budget = refineBudget
	if !s.found {
		s.budget = unsolvedBudget
	}
	for s.maxGroup = refinedMaxGroup; s.maxGroup <= len(sorted); s.maxGroup++ {
		s.refineWithinCap(sorted)
		if s.stopped || s.found && s.bestWidest <= s.maxGroup {
			return
		}
	}
}

func (s *search) refineWithinCap(sorted []int) {
	for parts := (len(sorted) + s.maxGroup - 1) / s.maxGroup; parts <= len(sorted); parts++ {
		if s.found && (parts > s.bestScore.ops+1 || s.bestScore.ops == parts-1 && s.bestScore.nonPlus == 0) {
			return
		}
		s.seen = make(map[string]struct{})
		s.scanLevel(sorted, parts)
		if s.stopped || s.found && s.bestScore.ops == parts-1 {
			return
		}
	}
}

func (s *search) scanLevel(sorted []int, parts int) {
	perm := make([]int, len(sorted))
	copy(perm, sorted)
	for {
		if !s.tick() || !s.groupings(perm, parts) {
			return
		}
		if !nextPermutation(perm) {
			return
		}
	}
}

func (s *search) groupings(remaining []int, parts int) bool {
	if len(remaining) == 0 {
		if s.extended {
			return s.tryTrees()
		}
		return s.tryOps()
	}
	if parts > 0 && s.maxGroup > 0 && len(remaining) > parts*s.maxGroup {
		return true
	}
	if parts == 1 {
		if remaining[0] == 0 && len(remaining) > 1 || s.maxGroup > 0 && len(remaining) > s.maxGroup {
			return true
		}
		return s.pushGroup(remaining, len(remaining), 0)
	}
	maxLen := len(remaining)
	if parts > 0 {
		maxLen = len(remaining) - (parts - 1)
	}
	if remaining[0] == 0 {
		maxLen = min(maxLen, 1)
	}
	if s.maxGroup > 0 {
		maxLen = min(maxLen, s.maxGroup)
	}
	nextParts := parts - 1
	if parts == 0 {
		nextParts = 0
	}
	for prefixLen := 1; prefixLen <= maxLen; prefixLen++ {
		if !s.pushGroup(remaining, prefixLen, nextParts) {
			return false
		}
	}
	return true
}

func (s *search) pushGroup(remaining []int, prefixLen, parts int) bool {
	s.numbers = append(s.numbers, digitsToNumber(remaining[:prefixLen]))
	ok := s.groupings(remaining[prefixLen:], parts)
	s.numbers = s.numbers[:len(s.numbers)-1]
	return ok
}

func (s *search) tryOps() bool {
	numOps := len(s.numbers) - 1
	s.ops = s.ops[:numOps]
	for i := range numOps {
		s.opIdx[i] = 0
		s.ops[i] = operators[0]
	}
	for {
		if !s.tick() {
			return false
		}
		if val, ok := evaluate(s.numbers, s.ops); ok && val == s.target {
			if s.offer(scoreOf(s.ops), widestOf(s.numbers), func() string { return formatFlat(s.numbers, s.ops) }) {
				return false
			}
		}
		i := 0
		for ; i < numOps; i++ {
			s.opIdx[i]++
			if s.opIdx[i] < len(operators) {
				s.ops[i] = operators[s.opIdx[i]]
				break
			}
			s.opIdx[i] = 0
			s.ops[i] = operators[0]
		}
		if i == numOps {
			return true
		}
	}
}

func (s *search) tick() bool {
	s.evals++
	return s.evals%ctxCheckInterval != 0 || s.checkLimits()
}

func (s *search) checkLimits() bool {
	if err := s.ctx.Err(); err != nil {
		if s.maxGroup == 0 {
			s.err = err
		}
		s.stopped = true
		return false
	}
	if s.maxGroup > 0 && s.evals >= s.budget {
		s.stopped = true
		return false
	}
	return true
}

func (s *search) offer(sc score, widest int, format func() string) (done bool) {
	if s.found && !sc.less(s.bestScore) {
		return false
	}
	s.found = true
	s.bestScore = sc
	s.bestWidest = widest
	s.bestExpr = format()
	if s.maxGroup == 0 {
		return true
	}
	if sc.nonPlus == 0 {
		s.stopped = true
		return true
	}
	return false
}

func evaluate(numbers []int, ops []byte) (int, bool) {
	sum, sign, term := 0, 1, numbers[0]
	for i, op := range ops {
		n := numbers[i+1]
		switch op {
		case '*':
			term *= n
		case '/':
			if n == 0 || term%n != 0 {
				return 0, false
			}
			term /= n
		case '+':
			sum += sign * term
			sign, term = 1, n
		case '-':
			sum += sign * term
			sign, term = -1, n
		}
	}
	return sum + sign*term, true
}

func nextPermutation(nums []int) bool {
	n := len(nums)
	i := n - 2
	for i >= 0 && nums[i] >= nums[i+1] {
		i--
	}
	if i < 0 {
		return false
	}
	j := n - 1
	for nums[j] <= nums[i] {
		j--
	}
	nums[i], nums[j] = nums[j], nums[i]
	reverse(nums[i+1:])
	return true
}

func reverse(nums []int) {
	for i, j := 0, len(nums)-1; i < j; i, j = i+1, j-1 {
		nums[i], nums[j] = nums[j], nums[i]
	}
}

func digitsToNumber(digits []int) int {
	num := 0
	for _, d := range digits {
		num = num*10 + d
	}
	return num
}
