// Package sample has comments for people, for tools and code that is turned off.
package sample

//go:generate stringer -type=Kind

import (
	"fmt" //nolint:depguard // this is the best way to do it
)

//

///////////////////////////////////////////////////////////////////////////////

//--- a line that is not of dashes only

//	an indented text of a comment

/*a block has no space at all, and that is fine*/

//export sample_run
func run() {}

//extern the_function_is_in_c
func external()

//go:noinline
func slow() {}

//sys	readFile(name string) (err error) = the_read
//sysnb getProcess() (id int)

func other() {} //nolint the code is of another project

//nosec the input is not from people
//noinspection GoUnusedFunction the editor should not say this
//region the functions of the package
//endregion of the region that is above
//lint:ignore U1000 this is used by the code of a tool
//revive:disable-next-line the name is that of the standard
//spell-checker:ignore the words of the next line
//counterfeiter:generate . Store
//+kubebuilder:object:root=true
//#nosec G101 this is not a secret
//@Summary This is the summary of a route
//https://example.com/the/address/of/a/page is not one of these
//line sample.go:12

//line numbers.go:1
//line numbers are the only text that this is for

// Code that is turned off.

func off(items []string) error {
	//fmt.Println("the value is not of the right type")
	//log.Printf("this is %s and that is %d", items[0], len(items))
	//if the.is && !of.not {
	//}
	//for the := range of {
	//return items, size, nil
	//first, second, third,
	//return the, is, not
	//return fmt.Errorf("the value is not the one of the file: %w",
	//err := the.is(of)
	//the = is.not
	//count++ // this is the number of lines
	//var first, last error
	//case int, string, bool:
	//case the, is, of:
	//default:
	//type options struct
	//in chan int
	//out, in chan<- the
	//name string, size int
	//unsigned long size
	//static int is_ok(void);
	//defer mu.Unlock()
	//x.Name   the.Type `json:"the_name_is_not"`
	//Message: "the value is not of the right type",
	//query := `SELECT the FROM is WHERE of = to`
	//items = append(items, "the value is not of the file")
	//return "the value is not of the file"
	//wg.Wait()
	//x.y.z
	//map[string]int

	return fmt.Errorf("a // comment in a string is not one: %v", items) //nolint:err113
}

// What is not a sentence for sure.

func short() {
	//done
	//skip ahead
	//first 2 words
	//Book 3.1 Section 2
	//0 is the first one (of 3)
	//1 2 3 4
	//size int8, count uint16
	//x² + y²
	//2 * the size is not a word
	//mnemonic V1, V2, M3
	//key=24 plaintext=51
	//"the name is not a word"
	//debug			/* the mode is not used */
	//first  second  third  fourth
}
