//go:build !linux && !windows

// @serenity-ignore-file prefer-inc-dec: goes after the constraint, before the package clause

package sample

func other(n int) int {
	n += 1

	return n
}
