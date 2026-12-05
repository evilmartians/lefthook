package config_test

import (
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/spf13/afero"

	"github.com/evilmartians/lefthook/v2/internal/config"
	"github.com/evilmartians/lefthook/v2/tests/helpers/gittest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/loggertest"
)

func TestLoader_Load_telemetry(t *testing.T) {
	root, err := filepath.Abs("")
	if err != nil {
		t.Fatal(err)
	}

	for name, tt := range map[string]struct {
		files map[string]string
		want  *config.Telemetry
	}{
		"yaml-enabled": {
			files: map[string]string{
				"lefthook.yml": "telemetry:\n  metrics: true\n",
			},
			want: &config.Telemetry{Metrics: true},
		},
		"yaml-disabled": {
			files: map[string]string{
				"lefthook.yml": "telemetry:\n  metrics: false\n",
			},
			want: &config.Telemetry{Metrics: false},
		},
		"toml-enabled": {
			files: map[string]string{
				"lefthook.toml": "[telemetry]\nmetrics = true\n",
			},
			want: &config.Telemetry{Metrics: true},
		},
		"json-enabled": {
			files: map[string]string{
				"lefthook.json": `{"telemetry": {"metrics": true}}`,
			},
			want: &config.Telemetry{Metrics: true},
		},
		"local-overrides-main": {
			files: map[string]string{
				"lefthook.yml":       "telemetry:\n  metrics: true\n",
				"lefthook-local.yml": "telemetry:\n  metrics: false\n",
			},
			want: &config.Telemetry{Metrics: false},
		},
		"local-enables": {
			files: map[string]string{
				"lefthook.yml":       "pre-commit:\n  jobs:\n    - run: echo\n",
				"lefthook-local.yml": "telemetry:\n  metrics: true\n",
			},
			want: &config.Telemetry{Metrics: true},
		},
		"section-absent": {
			files: map[string]string{
				"lefthook.yml": "pre-commit:\n  jobs:\n    - run: echo\n",
			},
			want: nil,
		},
	} {
		t.Run(name, func(t *testing.T) {
			fs := afero.Afero{Fs: afero.NewMemMapFs()}
			repo := gittest.NewRepositoryBuilder().Root(root).Fs(fs).Build()
			loader := config.NewLoader(repo, loggertest.New())

			for path, content := range tt.files {
				if err := fs.WriteFile(filepath.Join(root, path), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			cfg, err := loader.Load()
			if err != nil {
				t.Fatalf("Loader.Load() error = %v", err)
			}

			if !cmp.Equal(cfg.Telemetry, tt.want) {
				t.Errorf("Loader.Load().Telemetry = %v, want %v", cfg.Telemetry, tt.want)
			}
			if _, ok := cfg.Hooks["telemetry"]; ok {
				t.Errorf("Loader.Load().Hooks contains %q, want it treated as config", "telemetry")
			}
		})
	}
}
