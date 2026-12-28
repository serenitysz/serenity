package sample

func direct(job func()) {
	defer recover() // want `recover runs too early here to stop a panic; defer a function that calls it`

	job()
}

func argument(job func()) {
	defer println(recover()) // want `recover runs too early here to stop a panic; defer a function that calls it`

	job()
}

func nested(job func()) {
	defer func() {
		func() {
			recover() // want `nothing defers this function, so recover stops no panic; defer a function that calls it`
		}()
	}()

	job()
}

func plain(job func()) {
	job()

	if cause := recover(); cause != nil { // want `nothing defers plain, so recover stops no panic; defer a function that calls it`
		println("failed")
	}
}

func helper() {
	recover() // want `nothing defers helper, so recover stops no panic; defer a function that calls it`
}

func callsHelper(job func()) {
	defer func() {
		helper()
	}()

	job()
}

func (w worker) quit() {
	recover() // want `nothing defers quit, so recover stops no panic; defer a function that calls it`
}

type worker struct{}
