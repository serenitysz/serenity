package sample

import "testing"

func TestConvert_Negative(t *testing.T) {}

func BenchmarkConvert_Large(b *testing.B) {}

func FuzzConvert_Bytes(f *testing.F) {}

func ExampleA_OnChange() {}

func Testing_Helper() {} // want `exported function "Testing_Helper" does not match the configured naming pattern`

func Assert_Equal(t *testing.T) {} // want `exported function "Assert_Equal" does not match the configured naming pattern`
