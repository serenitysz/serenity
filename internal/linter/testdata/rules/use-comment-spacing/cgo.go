package sample

//int is_ok(int the_value);
//the comments of C are not of this rule
//#include <stdlib.h>
import "C"

var ok = C.is_ok(1)
