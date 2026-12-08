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
│ lint › exit status 1
────────────────────────────────────
✗ 1 failed · 10ms
  ✗ lint · 10ms · Add node executable to $PATH
```
