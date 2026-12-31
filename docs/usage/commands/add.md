---
title: "lefthook add"
---

## `lefthook add`

Installs the given hook to Git hook.

With argument `--dirs` creates the directories `.lefthook/<hook name>/` and `.lefthook-local/<hook name>/` if they don't exist. Use it before adding a script to configuration. If [`source_dir`](../../configuration/source_dir.md) or [`source_dir_local`](../../configuration/source_dir_local.md) is set, that directory is used instead of the default.

#### Example

```bash
$ lefthook add pre-push  --dirs
```

Describe pre-push commands in `lefthook.yml`:

```yml
pre-push:
  jobs:
    - script: "audit.sh"
      runner: bash
```

Edit the script:

```bash
$ vim .lefthook/pre-push/audit.sh
...
```

Run `git push` and lefthook will run `bash audit.sh` as a pre-push hook.
