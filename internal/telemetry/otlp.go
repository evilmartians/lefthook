package telemetry

import (
	"strconv"
	"time"
)

// These types mirror the OTLP protobuf messages in their JSON encoding:
// lowerCamelCase field names, 64-bit integers as decimal strings and enums as
// numbers. See https://opentelemetry.io/docs/specs/otlp/#json-protobuf-encoding.

type exportRequest struct {
	ResourceMetrics []resourceMetrics `json:"resourceMetrics"`
}

type resourceMetrics struct {
	Resource     resource       `json:"resource"`
	ScopeMetrics []scopeMetrics `json:"scopeMetrics"`
}

type resource struct {
	Attributes []keyValue `json:"attributes"`
}

type scopeMetrics struct {
	Scope   scope    `json:"scope"`
	Metrics []metric `json:"metrics"`
}

type scope struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
}

type metric struct {
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Unit        string    `json:"unit"`
	Histogram   histogram `json:"histogram"`
}

type histogram struct {
	AggregationTemporality int              `json:"aggregationTemporality"`
	DataPoints             []histogramPoint `json:"dataPoints"`
}

type histogramPoint struct {
	Attributes        []keyValue `json:"attributes"`
	StartTimeUnixNano string     `json:"startTimeUnixNano"`
	TimeUnixNano      string     `json:"timeUnixNano"`
	Count             string     `json:"count"`
	Sum               float64    `json:"sum"`
	Min               float64    `json:"min"`
	Max               float64    `json:"max"`
	BucketCounts      []string   `json:"bucketCounts"`
	ExplicitBounds    []float64  `json:"explicitBounds"`

	count   uint64
	buckets []uint64
}

type keyValue struct {
	Key   string   `json:"key"`
	Value anyValue `json:"value"`
}

type anyValue struct {
	StringValue string `json:"stringValue"`
}

func stringAttr(key, value string) keyValue {
	return keyValue{Key: key, Value: anyValue{StringValue: value}}
}

func newHistogramPoint(now time.Time, d time.Duration, attrs []keyValue) histogramPoint {
	s := d.Seconds()
	p := histogramPoint{
		Attributes:     attrs,
		TimeUnixNano:   strconv.FormatInt(now.UnixNano(), 10),
		Min:            s,
		Max:            s,
		ExplicitBounds: durationBuckets,
		buckets:        make([]uint64, len(durationBuckets)+1),
	}
	p.add(d)

	return p
}

func (p *histogramPoint) add(d time.Duration) {
	s := d.Seconds()
	p.count++
	p.Sum += s
	p.Min = min(p.Min, s)
	p.Max = max(p.Max, s)

	// OTLP buckets are upper-inclusive: bucket i holds bounds[i-1] < v <= bounds[i].
	i := 0
	for i < len(durationBuckets) && s > durationBuckets[i] {
		i++
	}
	p.buckets[i]++
}

func (r *Recorder) payload() exportRequest {
	start := strconv.FormatInt(r.startTime.UnixNano(), 10)
	finish := func(points []histogramPoint) []histogramPoint {
		for i := range points {
			points[i].StartTimeUnixNano = start
			points[i].Count = strconv.FormatUint(points[i].count, 10)
			points[i].BucketCounts = make([]string, len(points[i].buckets))
			for j, c := range points[i].buckets {
				points[i].BucketCounts[j] = strconv.FormatUint(c, 10)
			}
		}
		return points
	}

	var metrics []metric
	if len(r.hookPoints) > 0 {
		metrics = append(metrics, metric{
			Name:        "lefthook.hook.duration",
			Description: "Duration of a lefthook hook run.",
			Unit:        "s",
			Histogram:   histogram{AggregationTemporality: r.temporality, DataPoints: finish(r.hookPoints)},
		})
	}
	if len(r.jobPoints) > 0 {
		metrics = append(metrics, metric{
			Name:        "lefthook.job.duration",
			Description: "Duration of a lefthook job run. Skipped jobs are not recorded.",
			Unit:        "s",
			Histogram:   histogram{AggregationTemporality: r.temporality, DataPoints: finish(r.jobPoints)},
		})
	}

	return exportRequest{ResourceMetrics: []resourceMetrics{{
		Resource: resource{Attributes: r.resource},
		ScopeMetrics: []scopeMetrics{{
			Scope:   scope{Name: scopeName, Version: r.version},
			Metrics: metrics,
		}},
	}}}
}
