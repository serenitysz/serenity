package sample

import "io"

type client struct{}

func unnamed() (int, string, bool, error) { // want `function "unnamed" has 4 results; limit is 3`
	return 0, "", false, nil
}

func named() (width, height int, unit string, err error) { // want `function "named" has 4 results; limit is 3`
	return
}

func grouped() (a, b, c, d, e int) { // want `function "grouped" has 5 results; limit is 3`
	return
}

func blank() (_, _, _ int, _ error) { // want `function "blank" has 4 results; limit is 3`
	return
}

func (c *client) method() ( // want `function "method" has 4 results; limit is 3`
	r io.Reader,
	w io.Writer,
	n int64, // how many bytes
	err error,
) {
	return nil, nil, 0, nil
}

func (client) value() (int, int, int, int) { return 1, 2, 3, 4 } // want `function "value" has 4 results; limit is 3`

func generic[K comparable, V any](m map[K]V) (K, V, int, bool) { // want `function "generic" has 4 results; limit is 3`
	panic("not used")
}

func external() (a, b, c, d int) // want `function "external" has 4 results; limit is 3`

// It is no method, so no interface asks for its results.
func RGBA() (r, g, b, a uint32) { return } // want `function "RGBA" has 4 results; limit is 3`
