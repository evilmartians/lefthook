---
type: concept
title: use_stdin
source: "https://lefthook.dev/configuration/use_stdin/"
path: /configuration/use_stdin/
updated: 2026-12-09
okf:
  generated_by: "@docmd/plugin-okf"
  generated_at: "2026-12-09T12:01:50.607Z"
---
---
title: "use_stdin"
---

# `use_stdin`

::: callout info Note
If many commands or scripts have `use_stdin: true`, each of them receives the full data from stdin.
:::

Pass the stdin from the OS to the command/script.

#### Example

Use this option for the `pre-push` hook when you have a script that does `while read ...`. Without this option lefthook will hang: lefthook uses [pseudo TTY](https://github.com/creack/pty) by default, and it doesn't close stdin when all data is read.

```bash
# .lefthook/pre-push/do-the-magic.sh

remote="$1"
url="$2"

while read local_ref local_oid remote_ref remote_oid; do
  # ...
done
```

```yml
# lefthook.yml
pre-push:
  scripts:
    "do-the-magic.sh":
      runner: bash
      use_stdin: true
```
