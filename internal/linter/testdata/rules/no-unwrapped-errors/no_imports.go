package sample

func retry(run func() error) error {
	if err := run(); err != nil {
		// want `error value "err" in function "retry" should be wrapped before it is returned`
		return err
	}

	return run()
}
