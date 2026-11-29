package config

// Symbols replaces the marks printed before each job in the summary.
// An empty value keeps the default mark.
type Symbols struct {
	Success string `json:"success,omitempty" jsonschema:"description=Printed before a job that succeeded,example=✓"   mapstructure:"success,omitempty"`
	Failure string `json:"failure,omitempty" jsonschema:"description=Printed before a job that failed,example=✗"      mapstructure:"failure,omitempty"`
}
