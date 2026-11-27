package result

import "time"

type status int8

const (
	success status = iota
	failure
	skip
)

// Status is the machine-readable state of a Result.
type Status string

const (
	// StatusPassed means the job finished successfully.
	StatusPassed Status = "passed"
	// StatusFailed means the job ran and its own command exited with a non-zero code.
	StatusFailed Status = "failed"
	// StatusSkipped means the job did not run.
	StatusSkipped Status = "skipped"
	// StatusError means the job could not run, or did not run to completion.
	StatusError Status = "error"
)

// Result describes the outcome of a job, group, or hook.
type Result struct {
	Sub      []Result // Nil for jobs; non-nil for groups and hooks.
	Name     string
	text     string
	status   status
	exitCode *int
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

// Reason returns why the job was skipped, when that is known.
func (r Result) Reason() string {
	return r.text
}

// ExitCode returns the exit code of the command the job ran, when it is known.
func (r Result) ExitCode() (int, bool) {
	if r.exitCode == nil {
		return 0, false
	}

	return *r.exitCode, true
}

// Status returns the machine-readable state of the result. A group takes the
// combined state of its sub-results.
//
// A failure that carries an exit code comes from the job's own command, so it is
// reported as failed. Other failures — an invalid job, a timeout, an error while
// building the command — mean the job did not run to completion.
func (r Result) Status() Status {
	if len(r.Sub) > 0 {
		return Aggregate(r.Sub)
	}

	switch r.status {
	case success:
		return StatusPassed
	case failure:
		if r.exitCode != nil {
			return StatusFailed
		}

		return StatusError
	case skip:
		return StatusSkipped
	}

	return StatusError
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

// WithJobs marks a result as a group or hook and attaches its job results.
func (r Result) WithJobs(results []Result) Result {
	if results == nil {
		results = []Result{}
	}
	r.Sub = results
	return r
}

// WithExitCode records the exit code of the command that produced the result.
// Only set it for a command that actually ran.
func (r Result) WithExitCode(code int) Result {
	r.exitCode = &code

	return r
}

// Group combines the results of a group's jobs. duration is the time the group
// ran, which for parallel jobs is less than the sum of theirs.
func Group(name string, results []Result, duration time.Duration) Result {
	stat := success
	switch Aggregate(results) {
	case StatusSkipped:
		stat = skip
	case StatusFailed, StatusError:
		stat = failure
	case StatusPassed:
	}

	return Result{Name: name, status: stat, Duration: duration}.WithJobs(results)
}

// Aggregate returns the combined status of the given results: an error wins over
// a failure, a failure over a pass, and a run where nothing passed is skipped.
func Aggregate(results []Result) Status {
	var anyPassed, anyFailed bool

	for _, res := range results {
		switch res.Status() {
		case StatusError:
			return StatusError
		case StatusFailed:
			anyFailed = true
		case StatusPassed:
			anyPassed = true
		case StatusSkipped:
		}
	}

	switch {
	case anyFailed:
		return StatusFailed
	case anyPassed:
		return StatusPassed
	}

	return StatusSkipped
}
