// want 4 `write "//go:build !purego && (race || msan)": the file name says the rest already`

//
//go:build !purego && (arm64 || gccgo) && (race || msan)

package sample
