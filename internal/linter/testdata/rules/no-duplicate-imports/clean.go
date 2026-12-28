package sample

// #include <stdio.h>
import "C"

// #include <stdlib.h>
import "C"

import (
	"embed"
	_ "embed"
	. "fmt"
	"image/png"
	_ "image/png"

	"math/rand"
	. "math/rand/v2"
	randv2 "math/rand/v2"

	"example.com/a/yaml"
	yaml2 "example.com/b/yaml"

	_ "example.com/driver"
)

var _ = []any{embed.FS{}, Println, png.Encode, rand.Int, randv2.Int, Int, yaml.New, yaml2.New}
