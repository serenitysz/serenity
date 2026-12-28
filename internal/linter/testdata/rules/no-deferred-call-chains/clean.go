package sample

func other(t tracer) {
	stop := timed("other")
	defer stop()
	defer timed("late")
	defer t.start()
	defer func() {
		timed("inside")()
	}()

	timed("now")()
	defer t.with("a").start()
}

func (t tracer) with(name string) tracer { return t }
