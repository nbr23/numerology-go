package solver

import (
	"context"
	"fmt"
	"iter"
	"sort"
)

const MaxDigits = 12

const ctxCheckInterval = 4096

var operators = []rune{'+', '-', '*', '/'}

func Solve(ctx context.Context, digits []int, target int) (string, bool, error) {
	if len(digits) > MaxDigits {
		return "", false, fmt.Errorf("too many digits: %d, max %d", len(digits), MaxDigits)
	}
	perm := make([]int, len(digits))
	copy(perm, digits)
	sort.Ints(perm)

	return permuteAndSolve(ctx, perm, target)
}

func permuteAndSolve(ctx context.Context, perm []int, target int) (string, bool, error) {
	if len(perm) == 0 {
		return "", false, nil
	}

	for {
		result, found, err := solveForPermutation(ctx, perm, target)
		if err != nil || found {
			return result, found, err
		}
		if !nextPermutation(perm) {
			return "", false, nil
		}
	}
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

func solveForPermutation(ctx context.Context, digits []int, target int) (string, bool, error) {
	for grouping := range generateGroupings(digits) {
		if err := ctx.Err(); err != nil {
			return "", false, err
		}
		result, found, err := solveForGrouping(ctx, grouping, target)
		if err != nil || found {
			return result, found, err
		}
	}
	return "", false, nil
}

func generateGroupings(digits []int) iter.Seq[[]int] {
	return func(yield func([]int) bool) {
		generateGroupingsRecursive(digits, make([]int, 0, len(digits)), yield)
	}
}

func generateGroupingsRecursive(remaining []int, current []int, yield func([]int) bool) bool {
	if len(remaining) == 0 {
		result := make([]int, len(current))
		copy(result, current)
		return yield(result)
	}

	for prefixLen := 1; prefixLen <= len(remaining); prefixLen++ {
		num := digitsToNumber(remaining[:prefixLen])
		if !generateGroupingsRecursive(remaining[prefixLen:], append(current, num), yield) {
			return false
		}
	}
	return true
}

func digitsToNumber(digits []int) int {
	num := 0
	for _, d := range digits {
		num = num*10 + d
	}
	return num
}

func solveForGrouping(ctx context.Context, numbers []int, target int) (string, bool, error) {
	if len(numbers) == 1 {
		if numbers[0] == target {
			return fmt.Sprintf("%d", numbers[0]), true, nil
		}
		return "", false, nil
	}

	numOps := len(numbers) - 1
	totalCombos := 1
	for i := 0; i < numOps; i++ {
		totalCombos *= 4
	}

	for combo := 0; combo < totalCombos; combo++ {
		if combo%ctxCheckInterval == ctxCheckInterval-1 {
			if err := ctx.Err(); err != nil {
				return "", false, err
			}
		}
		ops := make([]rune, numOps)
		c := combo
		for i := 0; i < numOps; i++ {
			ops[i] = operators[c%4]
			c /= 4
		}

		val, ok := evalWithPrecedence(numbers, ops)
		if ok && val == target {
			return buildExprString(numbers, ops), true, nil
		}
	}
	return "", false, nil
}

func evalWithPrecedence(numbers []int, ops []rune) (int, bool) {
	nums := make([]int, len(numbers))
	copy(nums, numbers)
	opsCopy := make([]rune, len(ops))
	copy(opsCopy, ops)

	for i := 0; i < len(opsCopy); {
		if opsCopy[i] == '*' || opsCopy[i] == '/' {
			val, ok := applyOp(nums[i], opsCopy[i], nums[i+1])
			if !ok {
				return 0, false
			}
			nums = append(nums[:i], append([]int{val}, nums[i+2:]...)...)
			opsCopy = append(opsCopy[:i], opsCopy[i+1:]...)
		} else {
			i++
		}
	}

	result := nums[0]
	for i, op := range opsCopy {
		val, ok := applyOp(result, op, nums[i+1])
		if !ok {
			return 0, false
		}
		result = val
	}

	return result, true
}

func buildExprString(numbers []int, ops []rune) string {
	result := fmt.Sprintf("%d", numbers[0])
	for i, op := range ops {
		result += fmt.Sprintf("%c%d", op, numbers[i+1])
	}
	return result
}

func applyOp(a int, op rune, b int) (int, bool) {
	switch op {
	case '+':
		return a + b, true
	case '-':
		return a - b, true
	case '*':
		return a * b, true
	case '/':
		if b == 0 || a%b != 0 {
			return 0, false
		}
		return a / b, true
	}
	return 0, false
}
