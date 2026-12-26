package sample

type client struct{}

func six(a, b int, c string, d, e, f bool) {} // want `function "six" has 6 parameters; limit is 5`

func (c *client) unnamed(int, int, int, int, int, ...string) {} // want `function "unnamed" has 6 parameters; limit is 5`
