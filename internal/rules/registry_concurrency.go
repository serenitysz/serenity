package rules

var concurrencyRules = []RuleMetadata{
	{
		ID:       NoAtomicAssignID,
		Name:     "no-atomic-assign",
		Summary:  "Do not assign the result of a function of sync/atomic to the variable that it changes.",
		Message:  "atomic.%a changes %b already; the assignment is not atomic, and can undo what another goroutine does",
		Preset:   Recommended,
		Defaults: RuleConfig{Severity: "error"},
		Fixes:    IssueFixableFlag,
		Wrong: `
func hit(count *int64) {
	*count = atomic.AddInt64(count, 1)
}`,
		Right: `
func hit(count *int64) {
	atomic.AddInt64(count, 1)
}`,
		Same: []string{"revive atomic", "govet atomic"},
	},
	{
		ID:      NoCapturedResultsID,
		Name:    "no-captured-results",
		Summary: "Do not share a named result with a goroutine that can run after the function returns.",
		Message: "the goroutine uses the result %1 of a function that can return before it ends; " +
			"give it a variable of its own",
		Preset:   Recommended,
		Defaults: RuleConfig{Severity: "error"},
		Wrong: `
func load() (data []byte, err error) {
	go func() {
		data, err = fetch()
	}()

	return data, err
}`,
		Right: `
type answer struct {
	data []byte
	err  error
}

func load() ([]byte, error) {
	answers := make(chan answer, 1)

	go func() {
		data, err := fetch()
		answers <- answer{data, err}
	}()

	a := <-answers

	return a.data, a.err
}`,
		Same: []string{"revive datarace"},
	},
	{
		ID:       NoSyncByValueID,
		Name:     "no-sync-by-value",
		Summary:  "Pass a lock, and what has one, by pointer: a copy is another lock.",
		Message:  "a call copies the %b[ in %1]; use a pointer",
		Preset:   Recommended,
		Defaults: RuleConfig{Severity: "error"},
		Wrong: `
func work(wg sync.WaitGroup, job func()) {
	defer wg.Done()

	job()
}`,
		Right: `
func work(wg *sync.WaitGroup, job func()) {
	defer wg.Done()

	job()
}`,
		Same: []string{"revive waitgroup-by-value", "govet copylocks"},
	},
	{
		ID:      NoWaitgroupGoMisuseID,
		Name:    "no-waitgroup-go-misuse",
		Summary: "Do not call Done, or panic, in a function given to the Go method of a sync.WaitGroup.",
		Message: "{%a.Go calls Done when the function ends, so this one is once too many|" +
			"a function given to %a.Go must not panic}",
		Preset: Strict,
		Wrong: `
func runAll(jobs []func()) {
	var wg sync.WaitGroup
	for _, job := range jobs {
		wg.Go(func() {
			defer wg.Done()
			job()
		})
	}

	wg.Wait()
}`,
		Right: `
func runAll(jobs []func()) {
	var wg sync.WaitGroup
	for _, job := range jobs {
		wg.Go(job)
	}

	wg.Wait()
}`,
		Same: []string{"revive forbidden-call-in-wg-go"},
	},
	{
		ID:      UseWaitgroupGoID,
		Name:    "use-waitgroup-go",
		Summary: "Start a goroutine with the Go method of a sync.WaitGroup, which calls Add and Done itself.",
		Message: "use %a.Go, which calls %a.Add and %a.Done itself",
		Preset:  Strict,
		Fixes:   IssueFixableFlag,
		Wrong: `
func fetchAll(urls []string) {
	var wg sync.WaitGroup
	for _, url := range urls {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fetch(url)
		}()
	}

	wg.Wait()
}`,
		Right: `
func fetchAll(urls []string) {
	var wg sync.WaitGroup
	for _, url := range urls {
		wg.Go(func() {
			fetch(url)
		})
	}

	wg.Wait()
}`,
		Same: []string{"revive use-waitgroup-go", "modernize waitgroupgo"},
	},
}
