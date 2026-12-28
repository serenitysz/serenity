package sample

import "testing"

func Test_open_file(t *testing.T) {}

func BenchmarkStore_get(b *testing.B) {}

func ExampleStore_get() {}

func FuzzStore_get(f *testing.F) {}

func helper_name(t *testing.T) {} // want `name "helper_name" should be "helperName"`
