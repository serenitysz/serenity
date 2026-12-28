//This package is a sample of comments.

package sample

import "fmt"

// Longest returns the length of the longest word.
func Longest(words []string) int {
	//longest is the length of the longest word so far.
	//It is 0 for none.
	longest := 0 //the length so far

	//TODO
	for _, word := range words { //for each of the words
		//only the longest ones count
		if len(word) > longest {
			longest = len(word) //todo: this should be the number of runes
		}
	}

	return longest
}

type options struct {
	size int    //number of lines (or 0 for all of them)
	name string //don't use this one, it's old
	//FIXME(ana): not all of them are read
	path string /* a path */ //where to write the result
}

func marks() {
	//TODO:fix
	//BUG(ana) x = y
	//NOTE: "quoted"
	//XXX
}

func shapes(value any) {
	switch value {
	case 1: //capture loop variable
	case 2: //reuse existing instance
	case 3: //this field is "optional" in v2, but if it's set, we check it
	case 4: //getType() points to the type
	case 5: //port, proto, local_cidr are AND, no need to check here
	case 6: //returns ("", false) when there is none,
	case 7: //the value is x.  It can be y
	case 8: //default: that of the "file" is used
	case 9: //if the file is new, then there is no other one
	case 10: //lines have to be short
	case 11: //go is a nice language
	case 12: //返回新的切片
	case 13: //получить данные из базы
	case 14: //año de la fecha
	case 15: //non-existent files aren't read
	case 16: //the first 2 of them //nolint:mnd
	case 17: //v2 is not ready yet (since 1.19)
	}

	/* a block */ //with a comment that is not in a block
	fmt.Println() //the first; //and the second one
}

// A want at the end of a line would be a part of the comment.

// want 1 `comment has no space after //; add one`
// want 9 `comment has no space after //; add one`
// want 10 `comment has no space after //; add one`
// want 11 `comment has no space after //; add one`
// want 13 `comment has no space after //; add one`
// want 14 `comment has no space after //; add one`
// want 15 `comment has no space after //; add one`
// want 17 `comment has no space after //; add one`
// want 25 `comment has no space after //; add one`
// want 26 `comment has no space after //; add one`
// want 27 `comment has no space after //; add one`
// want 28 `comment has no space after //; add one`
// want 32 `comment has no space after //; add one`
// want 33 `comment has no space after //; add one`
// want 34 `comment has no space after //; add one`
// want 35 `comment has no space after //; add one`
// want 40 `comment has no space after //; add one`
// want 41 `comment has no space after //; add one`
// want 42 `comment has no space after //; add one`
// want 43 `comment has no space after //; add one`
// want 44 `comment has no space after //; add one`
// want 45 `comment has no space after //; add one`
// want 46 `comment has no space after //; add one`
// want 47 `comment has no space after //; add one`
// want 48 `comment has no space after //; add one`
// want 49 `comment has no space after //; add one`
// want 50 `comment has no space after //; add one`
// want 51 `comment has no space after //; add one`
// want 52 `comment has no space after //; add one`
// want 53 `comment has no space after //; add one`
// want 54 `comment has no space after //; add one`
// want 55 `comment has no space after //; add one`
// want 56 `comment has no space after //; add one`
// want 59 `comment has no space after //; add one`
