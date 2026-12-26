package sample

import "context"

func layout(id int, name string,
	ctx context.Context) { // want `parameter "ctx" in function "layout" has type context.Context and must be the first parameter`
}
