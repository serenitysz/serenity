package sample

import (
	str_conv "strconv" // want `import alias "str_conv" for package "strconv" does not match the configured naming rule`
	Text "strings"     // want `import alias "Text" for package "strings" does not match the configured naming rule`
)

func upper(n int) string { return Text.ToUpper(str_conv.Itoa(n)) }
