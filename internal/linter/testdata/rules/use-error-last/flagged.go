package sample

type file struct{}

func open(path string) (error, *file) { return nil, nil } // want `function "open" should return its error last`

func (f *file) read() (n int, err error, more string) { return 0, nil, "" } // want `function "read" should return its error last`

func both() (error, int, error, string) { return nil, 0, nil, "" } // want `function "both" should return its error last`

func three() (error, string, bool) { return nil, "", false } // want `function "three" should return its error last`

func oks() (err error, ok, more bool) { return nil, false, false } // want `function "oks" should return its error last`
