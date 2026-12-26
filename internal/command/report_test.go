package command

import (
	"bytes"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/evilmartians/lefthook/v2/internal/logger"
	"github.com/evilmartians/lefthook/v2/internal/run/result"
)

func Test_collectResults(t *testing.T) {
	nested := []result.Result{
		result.Group("outer", []result.Result{
			result.Success("format", time.Second),
			result.Group("inner", []result.Result{
				result.Failure("lint", "check the logs", time.Second),
				result.Skip("test", "no files"),
			}, time.Second),
			result.Success("build", time.Second),
		}, time.Second),
		result.Skip("skipped group", "by condition").WithJobs(nil),
		result.Success("docs", time.Second),
	}

	for name, tt := range map[string]struct {
		results []result.Result
		output  any
		counts  [resultStatusCount]int
		failed  bool
		rows    []string
	}{
		"nested": {
			results: nested,
			output:  true,
			counts:  [resultStatusCount]int{passedResult: 3, skippedResult: 1, failedResult: 1},
			failed:  true,
			rows: []string{
				"  ○ skipped group",
				"  ✓ docs",
				"  ✗ outer",
				"    ✓ format",
				"    ✓ build",
				"    ✗ inner",
				"      ○ test",
				"      ✗ lint",
			},
		},
		"success-only": {
			results: nested,
			output:  "success",
			counts:  [resultStatusCount]int{passedResult: 3, skippedResult: 1, failedResult: 1},
			failed:  true,
			rows: []string{
				"  ✓ docs",
				"  ✗ outer",
				"    ✓ format",
				"    ✓ build",
			},
		},
		"disabled-output": {
			results: nested,
			output:  false,
			counts:  [resultStatusCount]int{passedResult: 3, skippedResult: 1, failedResult: 1},
			failed:  true,
		},
		"group-failure": {
			results: []result.Result{result.Failure("invalid group", "group must have `jobs`", 0).WithJobs(nil)},
			output:  "failure",
			failed:  true,
			rows:    []string{"  ✗ invalid group"},
		},
		"warnings": {
			results: []result.Result{
				result.Group("group", []result.Result{
					result.Success("test", time.Second),
					result.Warning("audit", "check the logs", time.Second),
				}, time.Second),
				result.Success("docs", time.Second),
			},
			output: "failure",
			counts: [resultStatusCount]int{passedResult: 2, warnedResult: 1},
			rows: []string{
				"  ! group",
				"    ! audit",
			},
		},
		"no-jobs": {
			results: []result.Result{
				result.Group("empty group", nil, time.Second),
				result.Skip("skipped hook", "hook setting").WithJobs(nil),
			},
			output: true,
			rows:   []string{"  ○ empty group", "  ○ skipped hook"},
		},
		"empty": {output: true},
	} {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			log := logger.New(&buf)
			log.DisableColors()
			exLogger := log.NewExecutionLogger(tt.output)

			report := collectResults(exLogger, tt.results)
			if report.jobCounts != tt.counts {
				t.Errorf("collectResults() counts = %v, want %v", report.jobCounts, tt.counts)
			}
			if report.failed != tt.failed {
				t.Errorf("collectResults() failed = %t, want %t", report.failed, tt.failed)
			}
			var rows []string
			if resultTable := report.rows.buildTable(exLogger); resultTable != nil {
				data := resultTable.GetData()
				for i := range data.Rows() {
					rows = append(rows, data.At(i, 0))
				}
			}
			if !cmp.Equal(rows, tt.rows) {
				t.Errorf("buildTable() rows = %q, want %q", rows, tt.rows)
			}
		})
	}
}
