//go:build !linux && !windows

// @serenity-ignore-all prefer-inc-dec: goes after the constraint, before the package clause

package sample

func other(n int) int {
	n += 1

	return n
}
