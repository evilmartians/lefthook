package config

import "time"

type Script struct {
	Runner string `json:"runner,omitempty" mapstructure:"runner" toml:"runner,omitempty" yaml:"runner,omitempty"`
	Args   string `json:"args,omitempty"   mapstructure:"args"   toml:"args,omitempty"   yaml:",omitempty"`

	Skip     any               `json:"skip,omitempty"     jsonschema:"oneof_type=boolean;array" mapstructure:"skip"       toml:"skip,omitempty,inline" yaml:",omitempty"`
	Only     any               `json:"only,omitempty"     jsonschema:"oneof_type=boolean;array" mapstructure:"only"       toml:"only,omitempty,inline" yaml:",omitempty"`
	Tags     []string          `json:"tags,omitempty"     jsonschema:"oneof_type=string;array"  mapstructure:"tags"       toml:"tags,omitempty"        yaml:",omitempty"`
	Env      map[string]string `json:"env,omitempty"      mapstructure:"env"                    toml:"env,omitempty"      yaml:",omitempty"`
	Priority int               `json:"priority,omitempty" mapstructure:"priority"               toml:"priority,omitempty" yaml:",omitempty"`

	FailText    string        `json:"fail_text,omitempty"   koanf:"fail_text"                    mapstructure:"fail_text"     toml:"fail_text,omitempty"   yaml:"fail_text,omitempty"`
	Timeout     time.Duration `json:"timeout,omitempty"     jsonschema:"type=string,example=15s" mapstructure:"timeout"       toml:"timeout,omitempty"     yaml:",omitempty"`
	Interactive bool          `json:"interactive,omitempty" mapstructure:"interactive"           toml:"interactive,omitempty" yaml:",omitempty"`
	UseStdin    bool          `json:"use_stdin,omitempty"   koanf:"use_stdin"                    mapstructure:"use_stdin"     toml:"use_stdin,omitempty"   yaml:"use_stdin,omitempty"`
	StageFixed  bool          `json:"stage_fixed,omitempty" koanf:"stage_fixed"                  mapstructure:"stage_fixed"   toml:"stage_fixed,omitempty" yaml:"stage_fixed,omitempty"`
}

func ScriptsToJobs(scripts map[string]*Script) []*Job {
	items := make([]sortableJob, 0, len(scripts))
	for name, script := range scripts {
		items = append(items, sortableJob{
			job: &Job{
				Name:        name,
				Script:      name,
				Runner:      script.Runner,
				Args:        script.Args,
				FailText:    script.FailText,
				Timeout:     script.Timeout,
				Tags:        script.Tags,
				Env:         script.Env,
				Interactive: script.Interactive,
				UseStdin:    script.UseStdin,
				StageFixed:  script.StageFixed,
				Skip:        script.Skip,
				Only:        script.Only,
			},
			key: makeJobSortKey(script.Priority, name),
		})
	}
	return sortJobs(items)
}
