package sample

import (
	"fmt"
	"testing"
)

func lastUse(t *testing.T) {
	t.Error(fmt.Sprintf("got %d", 1)) // want `use t.Errorf(...) instead of t.Error(fmt.Sprintf(...))`
}
