package config

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/stretchr/testify/assert"
)

func TestScriptsToJobs(t *testing.T) {
	scripts := map[string]*Script{
		"check.sh": {
			Runner:   "bash",
			Priority: 150,
		},
		"10_test.sh": {
			Runner:     "bash",
			StageFixed: true,
		},
		"2_test.sh": {
			Runner:     "bash",
			StageFixed: true,
		},
		"first.sh": {
			Runner:   "bash",
			Priority: 1,
		},
		"last.sh": {
			Runner: "bash",
		},
	}

	jobs := ScriptsToJobs(scripts)

	assert.Equal(t, jobs, []*Job{
		{Name: "first.sh", Script: "first.sh", Runner: "bash"},
		{Name: "check.sh", Script: "check.sh", Runner: "bash"},
		{Name: "2_test.sh", Script: "2_test.sh", Runner: "bash", StageFixed: true},
		{Name: "10_test.sh", Script: "10_test.sh", Runner: "bash", StageFixed: true},
		{Name: "last.sh", Script: "last.sh", Runner: "bash"},
	})
}

func TestScriptsToJobsWithTimeout(t *testing.T) {
	scripts := map[string]*Script{
		"lint.sh": {
			Runner:   "bash",
			Timeout:  30 * time.Second,
			Priority: 1,
		},
		"test.sh": {
			Runner:  "bash",
			Timeout: 10 * time.Minute,
		},
	}

	jobs := ScriptsToJobs(scripts)

	assert.Equal(t, jobs, []*Job{
		{Name: "lint.sh", Script: "lint.sh", Runner: "bash", Timeout: 30 * time.Second},
		{Name: "test.sh", Script: "test.sh", Runner: "bash", Timeout: 10 * time.Minute},
	})
}

func TestScriptsToJobsWithNilEntries(t *testing.T) {
	for name, tt := range map[string]struct {
		scripts map[string]*Script
		want    []*Job
	}{
		"nil-only": {
			scripts: map[string]*Script{
				"empty.sh": nil,
			},
			want: []*Job{},
		},
		"mixed-nil-and-valid": {
			scripts: map[string]*Script{
				"empty.sh": nil,
				"lint.sh":  {Runner: "bash", Priority: 1},
				"test.sh":  {Runner: "bash"},
			},
			want: []*Job{
				{Name: "lint.sh", Script: "lint.sh", Runner: "bash"},
				{Name: "test.sh", Script: "test.sh", Runner: "bash"},
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			result := ScriptsToJobs(tt.scripts)
			if !cmp.Equal(result, tt.want) {
				t.Errorf("ScriptsToJobs() = %v, want %v", result, tt.want)
			}
		})
	}
}
