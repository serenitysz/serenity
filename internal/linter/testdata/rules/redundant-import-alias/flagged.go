package sample

import (
	v1 "example.com/api/v1" // want `import alias "v1" is redundant for package "example.com/api/v1"`
	foo "example.com/x/foo" // want `import alias "foo" is redundant for package "example.com/x/foo"`
	fmt "fmt"               // want `import alias "fmt" is redundant for package "fmt"`
	rand "math/rand/v2"     // want `import alias "rand" is redundant for package "math/rand/v2"`
	http "net/http"         // want `import alias "http" is redundant for package "net/http"`
	os "os"                 // want `import alias "os" is redundant for package "os"`
)

func serve() error {
	fmt.Println(os.Args, foo.Name, rand.Int(), v1.X)

	return http.ListenAndServe("", nil)
}
