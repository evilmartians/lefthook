---
type: concept
title: output
source: "https://lefthook.dev/configuration/output/"
path: /configuration/output/
updated: 2026-12-04
okf:
  generated_by: "@docmd/plugin-okf"
  generated_at: "2026-12-04T21:10:05.111Z"
---
---
title: "output"
---

# `output`

You can manage verbosity using the `output` config. You can specify what to print in your output by setting these values, which you need to have

Possible values are `meta,summary,success,failure,execution,execution_out,execution_info,skips`.
By default, all output values are enabled

You can also disable all output with setting `output: false`. In this case only errors will be printed.

#### Example

```yml
# lefthook.yml

output:
  - meta           # Print lefthook version
  - summary        # Print summary block (successful and failed steps)
  - empty_summary  # Print summary heading when there are no steps to run
  - success        # Print successful steps
  - failure        # Print failed steps printing
  - execution      # Print any execution logs
  - execution_out  # Print execution output
  - execution_info # Print job execution logging (`lint ❯ ...`)
  - skips          # Print "skip" (i.e. no files matched)
```

You can also override this list with the environment variable `LEFTHOOK_OUTPUT`:

```bash
LEFTHOOK_OUTPUT="meta,success,summary" lefthook run pre-commit
```
