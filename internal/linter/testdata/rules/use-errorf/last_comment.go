package sample

import (
	"fmt" // for the texts
	"testing"
)

func lastUseCommented(t *testing.T) {
	t.Error(fmt.Sprintf("got %d", 1)) // want `use t.Errorf(...) instead of t.Error(fmt.Sprintf(...))`
}
