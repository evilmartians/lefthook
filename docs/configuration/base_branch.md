---
title: "base_branch"
---

# `base_branch`

**Default:** the default branch of the remote (`origin/HEAD`)

The branch your branches are created from and merged into. When you push a branch for the first time, [`{push_files}`](./run.md) contains the files that changed since your branch left the base branch.

Set it if your team doesn't work from the default branch of the remote. Otherwise `{push_files}` also contains the files that differ between the two branches.

#### Example

```yml
# lefthook.yml

base_branch: develop

pre-push:
  jobs:
    - run: yarn lint {push_files}
```

::: callout info Note
- Use the name without the remote: `develop`, not `origin/develop`. Lefthook compares with the remote-tracking branch, so a local `develop` branch is not needed.
- Lefthook looks for the branch in the remote whose default branch it would use otherwise. If this default branch is unknown, the remote is `origin`.
- If the branch is not found, lefthook uses the default branch of the remote. Run with `--verbose` to see the Git commands.
- If the branch was pushed before, `{push_files}` contains the changes since the last push, and `base_branch` is not used.
:::
