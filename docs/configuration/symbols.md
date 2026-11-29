---
title: "symbols"
---

# `symbols`

**Default: `✔️` and `🥊`, or `✓` and `✗` when colors are disabled**

Set your own marks for the summary printed after the jobs. An option left out keeps its default mark.

#### Example

```yml
# lefthook.yml

symbols:
  success: "✓"
  failure: "✗"
```

```
summary: (done in 1.05 seconds)
✓ lint (0.52 seconds)
✗ test (1.03 seconds)
```
