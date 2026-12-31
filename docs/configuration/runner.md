---
title: "runner"
---

# `runner`

You should specify a runner for the script. This is a command that should execute a script file. It will be called the following way: `<runner> <path-to-script>` (e.g. `ruby .lefthook/pre-commit/lint.rb`).

A `powershell` runner given without arguments runs `.ps1` scripts as `powershell -File <path-to-script>`, so that Windows PowerShell runs them even when the path contains spaces. If you pass your own options, end them with `-File`, e.g. `runner: powershell -ExecutionPolicy Bypass -File`.

#### Example

```yml
# lefthook.yml

pre-commit:
  scripts:
    "lint.js":
      runner: node
    "check.go":
      runner: go run
```
