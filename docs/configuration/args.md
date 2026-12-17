---
title: "args"
---

# `args`

::: callout tip New feature
Added in lefthook `2.0.5`
:::

Use `args` to pass arguments to a script or append them to a `run` command under [`jobs`](./jobs.md). You can override `args` in `lefthook-local.yml`.

Scripts receive Git hook arguments by default. A nonempty `args` value replaces them. Commands receive Git hook arguments only when you include them in `run` or `args`.

Use `{0}` for all Git hook arguments or `{1}` for the first. See [supported templates](./run.md#run-supported-templates). The `{cmd}` template only works in `run` overrides.

#### Example

```yml
# lefthook.yml

pre-commit:
  jobs:
    - script: check-python-files.sh
      runner: bash
      args: "{staged_files}"
      glob: "*.py"

    - run: yarn lint
      args: "{staged_files}"
      glob:
        - "*.ts"
        - "*.js"
```
