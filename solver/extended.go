package solver

import (
	"math/bits"
	"slices"
	"strconv"
)

const valueLimit = 1 << 40

const maxStoredValues = 1_000_000

const (
	precAdd = iota + 1
	precMul
	precPow
	precLeaf
)

type entry struct {
	val    int
	lv, rv int
	left   uint16
	right  uint16
	sc     score
	op     byte
}

type valueSet struct {
	index map[int]int32
	items []entry
}

func (v *valueSet) offer(e entry) {
	if i, ok := v.index[e.val]; ok {
		if e.sc.less(v.items[i].sc) {
			v.items[i] = e
		}
		return
	}
	v.index[e.val] = int32(len(v.items))
	v.items = append(v.items, e)
}

func (v *valueSet) get(val int) entry {
	return v.items[v.index[val]]
}

func (s *search) tryTrees() bool {
	if s.maxGroup > refinedMaxGroup && widestOf(s.numbers) < s.maxGroup {
		return true
	}
	nums := slices.Clone(s.numbers)
	if !s.keepOrder {
		slices.Sort(nums)
	}
	s.keyBuf = s.keyBuf[:0]
	for _, n := range nums {
		s.keyBuf = strconv.AppendInt(s.keyBuf, int64(n), 10)
		s.keyBuf = append(s.keyBuf, ',')
	}
	if _, ok := s.seen[string(s.keyBuf)]; ok {
		return true
	}
	s.seen[string(s.keyBuf)] = struct{}{}

	if len(nums) == 1 {
		if nums[0] != s.target {
			return true
		}
		return !s.offer(score{}, widestOf(nums), func() string { return strconv.Itoa(nums[0]) })
	}

	full := 1<<len(nums) - 1
	sets := make([]valueSet, full+1)
	for i, n := range nums {
		sets[1<<i] = valueSet{index: map[int]int32{n: 0}, items: []entry{{val: n}}}
	}
	stored := 0
	for mask := 3; mask <= full; mask++ {
		if mask&(mask-1) == 0 || s.keepOrder && !contiguous(mask) {
			continue
		}
		top := mask == full
		if !top {
			sets[mask].index = make(map[int]int32)
		}
		for a := s.firstSplit(mask); a > 0; a = s.nextSplit(mask, a) {
			b := mask ^ a
			for _, l := range sets[a].items {
				for _, r := range sets[b].items {
					for i := range len(s.treeOps) {
						op := s.treeOps[i]
						if (op == '+' || op == '*') && a > b {
							continue
						}
						if !s.tick() {
							return false
						}
						val, ok := applyExtended(l.val, op, r.val)
						if !ok || top && val != s.target {
							continue
						}
						e := entry{
							val:   val,
							lv:    l.val,
							rv:    r.val,
							left:  uint16(a),
							right: uint16(b),
							sc:    combineScores(l, r, op),
							op:    op,
						}
						if top {
							if s.offer(e.sc, widestOf(nums), func() string { return formatTree(sets, e) }) {
								return false
							}
							continue
						}
						sets[mask].offer(e)
					}
				}
			}
		}
		stored += len(sets[mask].items)
		if stored > maxStoredValues {
			s.stopped = true
			return false
		}
	}
	return true
}

func (s *search) firstSplit(mask int) int {
	if s.keepOrder {
		return mask & -mask
	}
	return (mask - 1) & mask
}

func (s *search) nextSplit(mask, a int) int {
	if !s.keepOrder {
		return (a - 1) & mask
	}
	if a = a<<1 | mask&-mask; a == mask {
		return 0
	}
	return a
}

func contiguous(mask int) bool {
	m := mask >> bits.TrailingZeros(uint(mask))
	return m&(m+1) == 0
}

func combineScores(l, r entry, op byte) score {
	sc := score{
		ops:     l.sc.ops + r.sc.ops + 1,
		parens:  l.sc.parens + r.sc.parens,
		nonPlus: l.sc.nonPlus + r.sc.nonPlus,
		weight:  l.sc.weight + r.sc.weight + opWeight(op),
	}
	if op != '+' {
		sc.nonPlus++
	}
	if leftNeedsParens(op, l.op) {
		sc.parens++
	}
	if rightNeedsParens(op, r.op) {
		sc.parens++
	}
	return sc
}

func applyExtended(a int, op byte, b int) (int, bool) {
	var r int
	switch op {
	case '+':
		r = a + b
	case '-':
		r = a - b
	case '*':
		if b != 0 && abs(a) > valueLimit/abs(b) {
			return 0, false
		}
		r = a * b
	case '/':
		if b == 0 || a%b != 0 {
			return 0, false
		}
		r = a / b
	case '^':
		var ok bool
		if r, ok = power(a, b); !ok {
			return 0, false
		}
	}
	return r, abs(r) <= valueLimit
}

func power(base, exp int) (int, bool) {
	switch {
	case exp < 0 || base == 0 && exp == 0:
		return 0, false
	case base == 0 || base == 1:
		return base, true
	case base == -1:
		return 1 - 2*(exp%2), true
	case exp > 40:
		return 0, false
	}
	r := 1
	for range exp {
		if abs(r) > valueLimit/abs(base) {
			return 0, false
		}
		r *= base
	}
	return r, true
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func precedence(op byte) int {
	switch op {
	case '+', '-':
		return precAdd
	case '*', '/':
		return precMul
	case '^':
		return precPow
	}
	return precLeaf
}

func formatTree(sets []valueSet, e entry) string {
	if e.op == 0 {
		return strconv.Itoa(e.val)
	}
	l := sets[e.left].get(e.lv)
	r := sets[e.right].get(e.rv)
	ls := formatTree(sets, l)
	if leftNeedsParens(e.op, l.op) {
		ls = "(" + ls + ")"
	}
	rs := formatTree(sets, r)
	if rightNeedsParens(e.op, r.op) {
		rs = "(" + rs + ")"
	}
	return ls + string(e.op) + rs
}

func leftNeedsParens(parent, child byte) bool {
	p, c := precedence(parent), precedence(child)
	return c < p || parent == '^' && c == precPow
}

func rightNeedsParens(parent, child byte) bool {
	p, c := precedence(parent), precedence(child)
	return c < p || c == p && (parent == '-' || parent == '/')
}
