---
type: concept
title: telemetry
source: "https://lefthook.dev/configuration/telemetry/"
path: /configuration/telemetry/
updated: 2026-12-14
okf:
  generated_by: "@docmd/plugin-okf"
  generated_at: "2026-12-14T06:19:55.379Z"
---
---
title: "telemetry"
---

# `telemetry`

::: callout warning Experimental
This feature is experimental. Its configuration, metric names and attributes may change or be removed in any release.
:::

Export [OpenTelemetry](https://opentelemetry.io/) metrics for every `lefthook run`: how long hooks and jobs take, and how jobs finish. Use it to find slow or flaky hooks across a team.

Telemetry is **opt-in**. With `metrics` unset or `false`, lefthook makes no network calls. Setting `OTEL_*` environment variables alone never turns it on.

## `metrics`

**Default:** `false`

Export hook and job metrics over OTLP/HTTP, JSON-encoded. The [`LEFTHOOK_OTEL_METRICS`](../usage/envs/LEFTHOOK_OTEL_METRICS.md) environment variable overrides this value, and `OTEL_SDK_DISABLED=true` always turns it off.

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
| `OTEL_EXPORTER_OTLP_ENDPOINT` | Collector base URL; lefthook appends `/v1/metrics`. Default `http://localhost:4318`. |
| `OTEL_EXPORTER_OTLP_METRICS_ENDPOINT` | Full metrics URL, used as is. Takes precedence over `OTEL_EXPORTER_OTLP_ENDPOINT`. |
| `OTEL_EXPORTER_OTLP_HEADERS`, `OTEL_EXPORTER_OTLP_METRICS_HEADERS` | Extra request headers, e.g. an API key, as `key=value` pairs separated by commas. Values may be percent-encoded. |
| `OTEL_EXPORTER_OTLP_TIMEOUT`, `OTEL_EXPORTER_OTLP_METRICS_TIMEOUT` | Export request timeout in milliseconds. Lefthook caps it at 2 seconds, so longer values have no effect. |
| `OTEL_SERVICE_NAME` | Overrides the `service.name` resource attribute (default `lefthook`). |
| `OTEL_RESOURCE_ATTRIBUTES` | Extra resource attributes, e.g. `team=web,repo=shop`. |

Lefthook sends OTLP over HTTP with JSON encoding, which OpenTelemetry Collectors and most OTLP backends accept. `OTEL_EXPORTER_OTLP_PROTOCOL` is ignored: gRPC and protobuf aren't supported. Neither are compression or the client-certificate variables. HTTPS uses the system certificate pool, and `HTTPS_PROXY` is honored.

## Metrics

| Name | Type | Unit | Attributes |
|---|---|---|---|
| `lefthook.hook.duration` | Histogram | `s` | `lefthook.hook.name`, `lefthook.outcome` |
| `lefthook.job.duration` | Histogram | `s` | `lefthook.hook.name`, `lefthook.job.name`, `lefthook.outcome` |

`lefthook.outcome` is one of `success`, `failure` or `interrupted`. A histogram's count is the number of runs, so run and failure rates come from the same metrics. When a run is interrupted (for example with Ctrl-C), the jobs that failed because of it are recorded as `interrupted`, and jobs that had already succeeded stay `success`.

Skipped jobs aren't recorded: they take no time, and a large config would export far more skips than runs. A hook in which every job was skipped isn't recorded either, and makes no network call. Jobs inside a [`group`](./group.md) are recorded one by one, named by their group path joined with `/` (for example `lint/eslint`). A job without a `name` is recorded as `[<index>]`, its position in the job list, never as its `run` command.

Histogram buckets are in seconds: `0.005`, `0.01`, `0.025`, `0.05`, `0.1`, `0.25`, `0.5`, `1`, `2.5`, `5`, `10`, `30`, `60`, `120`, `300`.

The resource carries `service.name` (`lefthook`) and `service.version` (the lefthook version). `OTEL_SERVICE_NAME` and `OTEL_RESOURCE_ATTRIBUTES` override them. No host or process attributes are added.

### Temporality

Metrics use **delta** temporality by default. Every lefthook run is a separate, short-lived process, so cumulative series from different runs would overwrite each other in most backends. Set `OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE=cumulative` if your backend needs cumulative data. Any other value keeps delta, which is also what `lowmemory` selects for histograms.

## Privacy and cardinality

Lefthook doesn't attach repository names, paths, branch names, file lists, commands or usernames to metrics. Hook and job names come from your config, so keep them stable: a job name built from a template or a file name creates a new series per value. If you need more context, such as the repository, add it yourself with `OTEL_RESOURCE_ATTRIBUTES`.

## Failure handling

Telemetry never changes lefthook's output or exit code. Setup and export errors never go to stderr. They're only written to the debug log, which you can see with `--verbose` or [`LEFTHOOK_VERBOSE`](../usage/envs/LEFTHOOK_VERBOSE.md). Metrics are sent in one request when the run ends, and the request is capped at 2 seconds, so an unreachable collector can't stall a commit for long.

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
