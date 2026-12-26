package sample

import (
	foo "example.com/x/foo" // want `import alias "foo" is redundant for package "example.com/x/foo"`
	fmt "fmt"               // want `import alias "fmt" is redundant for package "fmt"`
	http "net/http"         // want `import alias "http" is redundant for package "net/http"`
	os "os"                 // want `import alias "os" is redundant for package "os"`
)

func serve() error {
	fmt.Println(os.Args, foo.Name)

	return http.ListenAndServe("", nil)
}
