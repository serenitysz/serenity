package sample

func uses(job func()) {
	defer inAnotherFile()

	job()
}
