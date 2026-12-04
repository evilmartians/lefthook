---
title: "telemetry"
---

# `telemetry`

Export [OpenTelemetry](https://opentelemetry.io/) metrics for every `lefthook run`: how long hooks and jobs take, and how jobs finish. Use it to find slow or flaky hooks across a team.

Telemetry is **opt-in**. With `metrics` unset or `false`, lefthook doesn't initialize OpenTelemetry and makes no network calls. Setting `OTEL_*` environment variables alone never turns it on.

## `metrics`

**Default:** `false`

Export hook and job metrics over OTLP/HTTP (protobuf). The [`LEFTHOOK_OTEL_METRICS`](../usage/envs/LEFTHOOK_OTEL_METRICS.md) environment variable overrides this value, and `OTEL_SDK_DISABLED=true` always turns it off.

```yml
# lefthook.yml

telemetry:
  metrics: true
```

Because the setting lives in config, you can enable it for yourself only, in `lefthook-local.yml`.

## Exporter settings

Lefthook reads the standard OpenTelemetry environment variables:

| Variable | Purpose |
|---|---|
| `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_EXPORTER_OTLP_METRICS_ENDPOINT` | Collector URL. Default `http://localhost:4318`. |
| `OTEL_EXPORTER_OTLP_HEADERS`, `OTEL_EXPORTER_OTLP_METRICS_HEADERS` | Extra request headers, e.g. an API key. |
| `OTEL_EXPORTER_OTLP_TIMEOUT`, `OTEL_EXPORTER_OTLP_METRICS_TIMEOUT` | Export request timeout. Lefthook caps the flush at 2 seconds, so longer values have no effect. |
| `OTEL_SERVICE_NAME` | Overrides the `service.name` resource attribute (default `lefthook`). |
| `OTEL_RESOURCE_ATTRIBUTES` | Extra resource attributes, e.g. `team=web,repo=shop`. |

Only OTLP over HTTP is supported. gRPC isn't.

## Metrics

| Name | Type | Unit | Attributes |
|---|---|---|---|
| `lefthook.hook.duration` | Histogram | `s` | `lefthook.hook.name`, `lefthook.outcome` |
| `lefthook.job.duration` | Histogram | `s` | `lefthook.hook.name`, `lefthook.job.name`, `lefthook.outcome` |
| `lefthook.job.runs` | Counter | `{run}` | `lefthook.hook.name`, `lefthook.job.name`, `lefthook.outcome` |

`lefthook.outcome` is one of `success`, `failure`, `skip` or `interrupted`. When a run is interrupted (for example with Ctrl-C), the jobs that failed because of it are recorded as `interrupted`; jobs that had already succeeded or been skipped keep their outcome.

Skipped jobs only increment `lefthook.job.runs`; they're not recorded in `lefthook.job.duration`. A skipped hook isn't recorded in `lefthook.hook.duration` either. Jobs inside a [`group`](./group.md) are recorded one by one, named by their group path joined with `/` (for example `lint/eslint`). A group that is skipped as a whole is recorded as one skipped job named after the group. A job without a `name` is recorded as `[<index>]`, its position in the job list, never as its `run` command.

Histogram buckets are in seconds: `0.005`, `0.01`, `0.025`, `0.05`, `0.1`, `0.25`, `0.5`, `1`, `2.5`, `5`, `10`, `30`, `60`, `120`, `300`.

The resource carries `service.name` (`lefthook`) and `service.version` (the lefthook version). `OTEL_SERVICE_NAME` and `OTEL_RESOURCE_ATTRIBUTES` override them. No host or process attributes are added.

### Temporality

Metrics use **delta** temporality by default. Every lefthook run is a separate, short-lived process, so cumulative series from different runs would overwrite each other in most backends. Set `OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE` to `cumulative`, `delta` or `lowmemory` to choose another one. An invalid value is ignored, and delta stays in effect.

## Privacy and cardinality

Lefthook doesn't attach repository names, paths, branch names, file lists, commands or usernames to metrics. Hook and job names come from your config, so keep them stable: a job name built from a template or a file name creates a new series per value. If you need more context, such as the repository, add it yourself with `OTEL_RESOURCE_ATTRIBUTES`.

## Failure handling

Telemetry never changes lefthook's output or exit code. Setup and export errors, including the OpenTelemetry SDK's own warnings, never go to stderr. They're only written to the debug log, which you can see with `--verbose` or [`LEFTHOOK_VERBOSE`](../usage/envs/LEFTHOOK_VERBOSE.md). Metrics are flushed when the run ends, and the flush is capped at 2 seconds, so an unreachable collector can't stall a commit for long.

## Example: send to a local collector

Run an [OpenTelemetry Collector](https://opentelemetry.io/docs/collector/) that prints what it receives:

```yml
# otel-collector.yml

receivers:
  otlp:
    protocols:
      http:
        endpoint: 0.0.0.0:4318

exporters:
  debug:
    verbosity: detailed

service:
  pipelines:
    metrics:
      receivers: [otlp]
      exporters: [debug]
```

```bash
docker run --rm -p 4318:4318 \
  -v "$PWD/otel-collector.yml:/etc/otelcol/config.yaml" \
  otel/opentelemetry-collector:latest
```

Then enable metrics and run a hook:

```bash
LEFTHOOK_OTEL_METRICS=1 \
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318 \
lefthook run pre-commit
```

The collector logs the `lefthook.*` metrics from the run.
