package sample

import "context"

// Nothing tells which parameter a comment is about, so there is no fix.
func comments(
	id int, // the id
	// want `parameter "ctx" in function "comments" has type context.Context and must be the first parameter`
	ctx context.Context,
	name string, // the name
) {
}
