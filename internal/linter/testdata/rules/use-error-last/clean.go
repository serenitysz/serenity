package sample

type errors []error

func one() error { return nil }

func two() (int, error) { return 0, nil }

func many() (error, error) { return nil, nil }

func named() (first, second error) { return nil, nil }

func found() (err error, ok bool) { return nil, false }

func last() (int, error, bool) { return 0, nil, false }

func none() {}

func several() ([]error, int) { return nil, 0 }

func list() (errors, int) { return nil, 0 }

func takes(err error, n int) {}
