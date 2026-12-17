---
title: "args"
---

# `args`

::: callout tip New feature
Added in lefthook `2.0.5`
:::

Use `args` to append arguments to a command or script. You can override them in `lefthook-local.yml`.

By default, Lefthook forwards Git hook arguments to scripts. Setting `args` replaces those arguments. Commands receive Git hook arguments only when you request them. Use `{0}` for all arguments or `{1}` for just the first.

See [supported templates](./run.md#run-supported-templates). The `{cmd}` template only works in `run` overrides.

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
