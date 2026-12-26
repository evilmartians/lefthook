---
title: "allow_failure"
---

# `allow_failure`

**Default: `false`**

When set to `true` a failure of the command or script does not fail the hook. The output is printed as usual, and the summary shows a warning. With [`piped`](./piped.md) the next jobs still run. This is useful for trying out a new check without blocking anyone.

#### Example

```yml
# lefthook.yml

pre-commit:
  jobs:
    - name: audit
      run: yarn audit
      allow_failure: true
      fail_text: Please update the packages
    - name: test
      run: yarn test
```

```bash
$ git commit -m 'fix: Some bug'

│ audit › exit status 1
│ test
────────────────────────────────────
! 1 warned · 1 passed · 20ms
  ✓ test   · 10ms
  ! audit  · 10ms · Please update the packages
```

::: callout info Note
- An exceeded `timeout` counts as a failure of the job. An invalid job configuration still fails the hook.
- Files changed by a failed job are not staged, even with [`stage_fixed`](./stage_fixed.md).
- The option has no effect on a [`group`](./group.md). Set it for the jobs inside the group.
:::
