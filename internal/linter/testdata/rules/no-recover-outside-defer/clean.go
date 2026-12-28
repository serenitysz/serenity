package sample

func literal(job func()) {
	defer func() {
		if cause := recover(); cause != nil {
			println("failed")
		}
	}()

	job()
}

func deferredTwice(job func()) {
	defer func() {
		defer recover()
	}()

	job()
}

func handle() {
	recover()
}

func (w *worker) handleAll() {
	recover()
}

func handlers(w *worker, job func()) {
	defer handle()
	defer w.handleAll()

	job()
}

func (w *worker) handleNext() {
	recover()
}

func chained(w *worker, job func()) {
	defer w.
		handleNext()

	job()
}

// Something else can defer these.
func given(run func(func())) {
	run(func() {
		recover()
	})

	stop := func() {
		recover()
	}

	defer stop()
}

func value() {
	recover()
}

var deferLater = value

func inAnotherFile() {
	recover()
}

// Any package can defer it.
func Recover() {
	recover()
}

func own(recover func() any) {
	recover()
}
