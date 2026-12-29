---
title: "glob"
---

# `glob`

You can set a glob to filter files for your command. This is only used if you use a file template in [`run`](./run.md) option or provide your custom [`files`](./files.md) command.

#### Example

```yml
# lefthook.yml

pre-commit:
  jobs:
    - name: lint
      run: yarn eslint {staged_files}
      glob: "*.{js,ts,jsx,tsx}"
```

::: callout info Note
From lefthook version `1.10.10` you can also provide a list of globs:

```yml
# lefthook.yml

pre-commit:
  jobs:
    - run: yarn lint {staged_files}
      glob:
        - "*.ts"
        - "*.js"
```
:::

For patterns that you can use see [this](https://tldp.org/LDP/GNU-Linux-Tools-Summary/html/x11655.htm) reference. We use [glob](https://github.com/gobwas/glob) library.

#### When using `root`

Globs are still calculated from the actual root of the git repo — `root` is ignored.

#### Behaviour of `**`

The `**` pattern matches **1 or more** directories deep (not zero or more, unlike most other tools). To match files at both the top level and nested, use separate patterns or opt-in to standard behavior with [`glob_matcher: doublestar`](./glob_matcher.md).

```yaml
glob: "src/**/*.js"  # does NOT match src/file.js
glob: "src/*.js"     # matches src/file.js only
```

#### Using `glob` without a files template in `run`

Without a file template in [`run`](./run.md), Lefthook applies `glob` to staged paths for `pre-commit` and to changed paths in the pushed refs for `pre-push`. Unless the job uses `file_types`, paths deleted by pushed commits count for this check even though `{push_files}` omits them. If no paths remain, Lefthook skips the command.

```yml
# lefthook.yml

pre-commit:
  jobs:
    - name: lint
      run: npm run lint # skipped if no .js files staged
      glob: "*.js"
```
