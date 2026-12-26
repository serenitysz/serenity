package sample

var name = "xxxxxxxxxxxxxxxxxxxxxx" // want `line has 81 characters; limit is 80`

func tabs() string {
	// want `line has 81 characters; limit is 80`
	return "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"
}

// want `line has 81 characters; limit is 80`
var accents = "ééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééé"
