package config

// Telemetry holds opt-in OpenTelemetry settings. Nothing is exported unless
// metrics are enabled here or through LEFTHOOK_OTEL_METRICS; OTEL_* endpoint
// variables alone never turn export on.
type Telemetry struct {
	Metrics bool `json:"metrics,omitempty" jsonschema:"description=Export OpenTelemetry metrics for hook and job runs over OTLP/HTTP. Configure the exporter with the standard OTEL_* environment variables.,default=false" mapstructure:"metrics,omitempty" toml:"metrics,omitempty" yaml:"metrics,omitempty"`
}
