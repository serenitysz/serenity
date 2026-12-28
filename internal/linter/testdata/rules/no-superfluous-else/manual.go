package sample

func open() error { return nil }

// The else uses a name of the if.
func scoped() error {
	if err := open(); err != nil {
		return err
	} else { // want `the if block ends with a return, so drop this else and outdent its code`
		return err
	}
}

func scopedAbove() error {
	if err := open(); err != nil {
		return err
	} else if n := 1; n > 0 {
		return nil
	} else { // want `the if block ends with a return, so drop this else and outdent its code`
		return err
	}
}

// The code after the else would see its names.
func hides(n int) int {
	m := 1

	if n > 0 {
		return 1
	} else { // want `the if block ends with a return, so drop this else and outdent its code`
		m := n
		println(m)
	}

	return m
}

// There is another one with the same name, even if it is a parameter.
func again(n int) {
	if n > 0 {
		return
	} else { // want `the if block ends with a return, so drop this else and outdent its code`
		n := 2
		println(n)
	}
}

func commented(n int) int {
	if n > 0 {
		return 1
	} else /* or else */ { // want `the if block ends with a return, so drop this else and outdent its code`
		return 2
	}
}

// The comment after the brace would join the one above it.
func ends(n int) {
	if n > 0 {
		return
	} else { // want `the if block ends with a return, so drop this else and outdent its code`
		println(n) // n
	} // end
}

// Only the first condition is known to be false in the last else.
func labeled(n int) {
end:
	if n > 0 {
		return
	} else { // want `the if block ends with a return, so drop this else and outdent its code`
		n++
		goto end
	}
}

// Each case has the name of a type switch.
func switched(x any) {
	switch v := x.(type) {
	case int:
		if v > 9 {
			return
		} else { // want `the if block ends with a return, so drop this else and outdent its code`
			v := v + 1
			println(v)
		}
	}
}
