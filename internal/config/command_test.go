package config_test

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/evilmartians/lefthook/v2/internal/config"
)

func TestCommandsToJobs(t *testing.T) {
	for name, tt := range map[string]struct {
		commands map[string]*config.Command
		want     []*config.Job
	}{
		"priority-numeric-alpha": {
			commands: map[string]*config.Command{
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
				"earliest": {
					Run:      "echo",
					Priority: -5,
				},
				"2lint": {
					Run:        "echo",
					StageFixed: true,
				},
				"last": {
					Run: "echo",
				},
				"alpha": {
					Run: "echo",
				},
			},
			want: []*config.Job{
				{Name: "earliest", Run: "echo"},
				{Name: "first", Run: "echo"},
				{Name: "check", Run: "echo"},
				{Name: "2lint", Run: "echo", StageFixed: true},
				{Name: "10lint", Run: "echo", StageFixed: true},
				{Name: "alpha", Run: "echo"},
				{Name: "last", Run: "echo"},
			},
		},
		"equal-ties": {
			commands: map[string]*config.Command{
				"zebra":  {Run: "echo", Priority: 7},
				"amber":  {Run: "echo", Priority: 7},
				"middle": {Run: "echo", Priority: 7},
				"3_zeta": {Run: "echo"},
				"3_alfa": {Run: "echo"},
				"3_mid":  {Run: "echo"},
			},
			want: []*config.Job{
				{Name: "amber", Run: "echo"},
				{Name: "middle", Run: "echo"},
				{Name: "zebra", Run: "echo"},
				{Name: "3_alfa", Run: "echo"},
				{Name: "3_mid", Run: "echo"},
				{Name: "3_zeta", Run: "echo"},
			},
		},
		"with-timeout": {
			commands: map[string]*config.Command{
				"lint": {
					Run:      "echo lint",
					Timeout:  60 * time.Second,
					Priority: 1,
				},
				"test": {
					Run:     "echo test",
					Timeout: 5 * time.Minute,
				},
			},
			want: []*config.Job{
				{Name: "lint", Run: "echo lint", Timeout: 60 * time.Second},
				{Name: "test", Run: "echo test", Timeout: 5 * time.Minute},
			},
		},
		"numeric-overflow": {
			commands: map[string]*config.Command{
				"99999999999999999999_huge": {Run: "echo"},
				"2_valid":                   {Run: "echo"},
				"z_end":                     {Run: "echo"},
			},
			want: []*config.Job{
				{Name: "2_valid", Run: "echo"},
				{Name: "99999999999999999999_huge", Run: "echo"},
				{Name: "z_end", Run: "echo"},
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := config.CommandsToJobs(tt.commands)
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("config.CommandsToJobs() did not match expected jobs (-want +got):\n%s", diff)
			}
		})
	}
}
