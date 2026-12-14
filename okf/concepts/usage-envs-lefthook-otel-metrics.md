---
type: concept
title: LEFTHOOK_OTEL_METRICS
source: "https://lefthook.dev/usage/envs/LEFTHOOK_OTEL_METRICS/"
path: /usage/envs/LEFTHOOK_OTEL_METRICS/
updated: 2026-12-14
okf:
  generated_by: "@docmd/plugin-okf"
  generated_at: "2026-12-14T06:19:55.386Z"
---
---
title: "LEFTHOOK_OTEL_METRICS"
---

## `LEFTHOOK_OTEL_METRICS`

::: callout warning Experimental
This feature is experimental. Its configuration, metric names and attributes may change or be removed in any release.
:::

Use `LEFTHOOK_OTEL_METRICS=1` (or `true`) to export OpenTelemetry metrics for a run, and `LEFTHOOK_OTEL_METRICS=0` (or `false`) to turn export off. This overrides the [`telemetry.metrics`](../../configuration/telemetry.md) config option. Values are case-insensitive, and surrounding whitespace is ignored. When the variable is unset or has any other value, the config value applies. `OTEL_SDK_DISABLED=true` turns export off whatever this variable says.

The exporter is configured with the standard `OTEL_EXPORTER_OTLP_*` variables. See [`telemetry`](../../configuration/telemetry.md) for details.

#### Example

```bash
LEFTHOOK_OTEL_METRICS=1 OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318 lefthook run pre-commit
```
