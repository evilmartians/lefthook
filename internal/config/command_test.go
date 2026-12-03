package config

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/stretchr/testify/assert"
)

func TestCommandsToJobs(t *testing.T) {
	commands := map[string]*Command{
		"check": {
			Run:      "echo",
			Priority: 150,
		},
		"10lint": {
			Run:        "echo",
			StageFixed: true,
		},
		"first": {
			Run:      "echo",
			Priority: 1,
		},
		"2lint": {
			Run:        "echo",
			StageFixed: true,
		},
		"last": {
			Run: "echo",
		},
	}

	jobs := CommandsToJobs(commands)

	assert.Equal(t, jobs, []*Job{
		{Name: "first", Run: "echo"},
		{Name: "check", Run: "echo"},
		{Name: "2lint", Run: "echo", StageFixed: true},
		{Name: "10lint", Run: "echo", StageFixed: true},
		{Name: "last", Run: "echo"},
	})
}

func TestCommandsToJobsWithTimeout(t *testing.T) {
	commands := map[string]*Command{
		"lint": {
			Run:      "echo lint",
			Timeout:  60 * time.Second,
			Priority: 1,
		},
		"test": {
			Run:     "echo test",
			Timeout: 5 * time.Minute,
		},
	}

	jobs := CommandsToJobs(commands)

	assert.Equal(t, jobs, []*Job{
		{Name: "lint", Run: "echo lint", Timeout: 60 * time.Second},
		{Name: "test", Run: "echo test", Timeout: 5 * time.Minute},
	})
}

func TestCommandsToJobsWithNilEntries(t *testing.T) {
	for name, tt := range map[string]struct {
		commands map[string]*Command
		want     []*Job
	}{
		"nil-only": {
			commands: map[string]*Command{
				"empty": nil,
			},
			want: []*Job{},
		},
		"mixed-nil-and-valid": {
			commands: map[string]*Command{
				"empty": nil,
				"lint":  {Run: "echo lint", Priority: 1},
				"test":  {Run: "echo test"},
			},
			want: []*Job{
				{Name: "lint", Run: "echo lint"},
				{Name: "test", Run: "echo test"},
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			result := CommandsToJobs(tt.commands)
			if !cmp.Equal(result, tt.want) {
				t.Errorf("CommandsToJobs() = %v, want %v", result, tt.want)
			}
		})
	}
}
