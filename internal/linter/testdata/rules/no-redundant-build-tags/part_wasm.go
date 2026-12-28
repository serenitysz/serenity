//go:build (js && wasm) || (wasip1 && wasm && !tinygo)

package sample

// want 1 `write "//go:build js || (wasip1 && !tinygo)": the file name says the rest already`
