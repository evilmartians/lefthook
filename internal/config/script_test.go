package config

import (
	"testing"
	"time"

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
			Runner:       "bash",
			StageFixed:   true,
			AllowFailure: true,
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
		{Name: "2_test.sh", Script: "2_test.sh", Runner: "bash", StageFixed: true, AllowFailure: true},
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

func Test_parseNum(t *testing.T) {
	for name, tt := range map[string]struct {
		input string
		want  int
	}{
		"empty": {
			input: "",
			want:  -1,
		},
		"ascii-prefix": {
			input: "12_test.sh",
			want:  12,
		},
		"ascii-only": {
			input: "10",
			want:  10,
		},
		"no-digit-prefix": {
			input: "lint.sh",
			want:  -1,
		},
		"fullwidth-digit-prefix": {
			input: "１_script.sh",
			want:  -1,
		},
		"arabic-digit-prefix": {
			input: "١٢_script.sh",
			want:  -1,
		},
		"ascii-before-fullwidth": {
			input: "12１-script",
			want:  12,
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got := parseNum(tt.input); got != tt.want {
				t.Errorf("parseNum(%q) = %d, want %d", tt.input, got, tt.want)
			}
		})
	}
}
