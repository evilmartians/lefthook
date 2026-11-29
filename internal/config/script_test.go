package config_test

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/evilmartians/lefthook/v2/internal/config"
)

func TestScriptsToJobs(t *testing.T) {
	for name, tt := range map[string]struct {
		scripts map[string]*config.Script
		want    []*config.Job
	}{
		"priority-numeric-alpha": {
			scripts: map[string]*config.Script{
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
				"early.sh": {
					Runner:   "bash",
					Priority: -2,
				},
				"last.sh": {
					Runner: "bash",
				},
				"alpha.sh": {
					Runner: "bash",
				},
			},
			want: []*config.Job{
				{Name: "early.sh", Script: "early.sh", Runner: "bash"},
				{Name: "first.sh", Script: "first.sh", Runner: "bash"},
				{Name: "check.sh", Script: "check.sh", Runner: "bash"},
				{Name: "2_test.sh", Script: "2_test.sh", Runner: "bash", StageFixed: true},
				{Name: "10_test.sh", Script: "10_test.sh", Runner: "bash", StageFixed: true},
				{Name: "alpha.sh", Script: "alpha.sh", Runner: "bash"},
				{Name: "last.sh", Script: "last.sh", Runner: "bash"},
			},
		},
		"equal-ties": {
			scripts: map[string]*config.Script{
				"omega.sh": {Runner: "bash", Priority: 4},
				"beta.sh":  {Runner: "bash", Priority: 4},
				"delta.sh": {Runner: "bash", Priority: 4},
				"8_z.sh":   {Runner: "bash"},
				"8_a.sh":   {Runner: "bash"},
				"8_m.sh":   {Runner: "bash"},
			},
			want: []*config.Job{
				{Name: "beta.sh", Script: "beta.sh", Runner: "bash"},
				{Name: "delta.sh", Script: "delta.sh", Runner: "bash"},
				{Name: "omega.sh", Script: "omega.sh", Runner: "bash"},
				{Name: "8_a.sh", Script: "8_a.sh", Runner: "bash"},
				{Name: "8_m.sh", Script: "8_m.sh", Runner: "bash"},
				{Name: "8_z.sh", Script: "8_z.sh", Runner: "bash"},
			},
		},
		"with-timeout": {
			scripts: map[string]*config.Script{
				"lint.sh": {
					Runner:   "bash",
					Timeout:  30 * time.Second,
					Priority: 1,
				},
				"test.sh": {
					Runner:  "bash",
					Timeout: 10 * time.Minute,
				},
			},
			want: []*config.Job{
				{Name: "lint.sh", Script: "lint.sh", Runner: "bash", Timeout: 30 * time.Second},
				{Name: "test.sh", Script: "test.sh", Runner: "bash", Timeout: 10 * time.Minute},
			},
		},
		"numeric-overflow": {
			scripts: map[string]*config.Script{
				"99999999999999999999_huge.sh": {Runner: "bash"},
				"2_valid.sh":                   {Runner: "bash"},
				"z_end.sh":                     {Runner: "bash"},
			},
			want: []*config.Job{
				{Name: "2_valid.sh", Script: "2_valid.sh", Runner: "bash"},
				{Name: "99999999999999999999_huge.sh", Script: "99999999999999999999_huge.sh", Runner: "bash"},
				{Name: "z_end.sh", Script: "z_end.sh", Runner: "bash"},
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := config.ScriptsToJobs(tt.scripts)
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("config.ScriptsToJobs() did not match expected jobs (-want +got):\n%s", diff)
			}
		})
	}
}
