package sample

func timed(name string) func() { return func() {} }

type tracer struct{}

func (tracer) start() func() { return func() {} }

func work(t tracer) {
	defer timed("work")()                        // want `only the last call of this chain is deferred, and timed runs at once; give the first one a line of its own`
	defer t.start()()                            // want `only the last call of this chain is deferred, and t.start runs at once; give the first one a line of its own`
	defer (timed("again"))()                     // want `only the last call of this chain is deferred, and timed runs at once; give the first one a line of its own`
	defer func() func() { return func() {} }()() // want `only the last call of this chain is deferred; give the first one a line of its own`
}
