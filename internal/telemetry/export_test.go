package telemetry

import sdkmetric "go.opentelemetry.io/otel/sdk/metric"

func WithReader(opts Options, reader sdkmetric.Reader) Options {
	opts.reader = reader
	return opts
}

func (r *Recorder) IsNoop() bool {
	return r.provider == nil
}
