// @serenity-ignore prefer-inc-dec: meant for the file // want `suppression covers only the package clause; use "@serenity-ignore-file" for the whole file`
package sample

func packageClause(n int) int {
	n += 1 // want `use ++ or -- instead of += 1 or -= 1 for "n" in function "packageClause"`

	return n
}
