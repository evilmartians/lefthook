---
type: concept
title: CI
source: "https://lefthook.dev/usage/envs/CI/"
path: /usage/envs/CI/
updated: 2026-12-04
okf:
  generated_by: "@docmd/plugin-okf"
  generated_at: "2026-12-04T20:12:25.859Z"
---
---
title: "CI"
---

## `CI`

When using NPM package `lefthook`, set `CI=true` in your CI (if it does not set it automatically) to prevent lefthook from installing hooks in the postinstall script:

```bash
CI=true npm install
CI=true yarn install
CI=true pnpm install
```

::: callout info Note
Set `LEFTHOOK=1` or `LEFTHOOK=true` to override this behavior and install hooks in the postinstall script (despite `CI=true`).
:::

