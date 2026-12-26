package sample

// Only this platform changes its limit.
var limit = 1

func raise() { limit += 1 } // want `use ++ or -- instead of += 1 or -= 1 for "limit" in function "raise"`
