// @serenity-ignore-file prefer-inc-dec: covers the whole file

package sample

type size struct{} // want `struct "size" is empty; add fields or use an explicit marker type`

func fileWide(n int) int {
	n += 1

	n -= 1

	return n
}
