package result

import "time"

type status int8

const (
	success status = iota
	failure
	skip
)

// Result contains name of a command/script, an optional fail string, and execution duration.
type Result struct {
	Sub      []Result
	Name     string
	text     string
	status   status
	Duration time.Duration
}

func (r Result) Successful() bool {
	return r.status == success
}

func (r Result) Failed() bool {
	return r.status == failure
}

func (r Result) Skipped() bool {
	return r.status == skip
}

func (r Result) Text() string {
	return r.text
}

func Skip(name, reason string) Result {
	return Result{Name: name, status: skip, text: reason}
}

func Success(name string, duration time.Duration) Result {
	return Result{Name: name, status: success, Duration: duration}
}

func Failure(name, text string, duration time.Duration) Result {
	return Result{Name: name, status: failure, text: text, Duration: duration}
}

// Group combines the results of a group's jobs. duration is the time the group
// ran, which for parallel jobs is less than the sum of theirs.
func Group(name string, results []Result, duration time.Duration) Result {
	stat := success
	allSkip := true
	for _, res := range results {
		switch res.status {
		case success:
			allSkip = false
		case failure:
			stat = failure
			allSkip = false
		case skip:
		}
	}

	if allSkip {
		stat = skip
	}

	return Result{Name: name, status: stat, Sub: results, Duration: duration}
}
