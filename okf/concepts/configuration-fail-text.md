---
type: concept
title: fail_text
source: "https://lefthook.dev/configuration/fail_text/"
path: /configuration/fail_text/
updated: 2026-12-05
okf:
  generated_by: "@docmd/plugin-okf"
  generated_at: "2026-12-05T15:21:56.791Z"
---
---
title: "fail_text"
---

# `fail_text`

You can specify a text to show when the command or script fails.

#### Example

```yml
# lefthook.yml

pre-commit:
  commands:
    lint:
      run: yarn lint
      fail_text: Add node executable to $PATH
```

```bash
$ git commit -m 'fix: Some bug'

› lefthook v2.2.4 · pre-commit
│ lint ❯ exit status 1
────────────────────────────────────
✗ 1 failed · 10ms
  ✗ lint · 10ms · Add node executable to $PATH
```
