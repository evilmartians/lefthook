---
title: "run"
---

# `run`

This is a mandatory option for a command, which specifies the actual command to be run using the `sh` shell.

You can use files templates that will be substituted with the appropriate files on execution:

- `{files}` - custom [`files`](./files.md) command result.
- `{staged_files}` - staged files which you try to commit.
- `{push_files}` - files that are committed but not pushed.
- `{all_files}` - all files tracked by git.
- `{cmd}` - shorthand for the command from `lefthook.yml`.
- `{0}` - shorthand for the single space-joint string of git hook arguments.
- `{1}` - shorthand for the 1-st git hook argument (and so on for `{2}`, `{3}`, etc.)
  Git arguments are shell-escaped, so an argument with spaces stays a single argument. You don't need to quote these shorthands: surrounding quotes (`"{1}"`, `'{1}'`) are dropped, same as for files.
- `{lefthook_job_name}` - current job/command/script name

::: callout info Note
Command line length has a limit on every system. If your list of files is quite long, lefthook splits your files list to fit in the limit and runs few commands sequentially.
:::

#### Example

Run `yarn lint` on `pre-commit` hook.

```yml
# lefthook.yml

pre-commit:
  commands:
    lint:
      run: yarn lint
```

#### `{files}` template

Run `go vet` only on files listed with `git ls-files -m` command with `.go` extension.

```yml
# lefthook.yml

pre-commit:
  commands:
    govet:
      files: git ls-files -m
      glob: "*.go"
      run: go vet -- {files}
```

#### `{staged_files}`

Run `yarn eslint` only on staged files with `.js`, `.ts`, `.jsx`, and `.tsx` extensions.

```yml
# lefthook.yml

pre-commit:
  commands:
    eslint:
      glob: "*.{js,ts,jsx,tsx}"
      run: yarn eslint {staged_files}
```

#### `{push_files}`

If you want to lint files only before pushing them.

When Git invokes `pre-push`, `{push_files}` uses the ref updates supplied by Git,
including branches other than the checked-out branch. Multiple ref updates are
combined without duplicate paths. Deleted files and deleted refs are excluded.

For jobs without a file placeholder, paths deleted by a pushed commit count
when matching path filters and deciding whether to run the job. This also
applies when the pushed branch is not checked out. Jobs with `file_types`
still exclude deleted paths because they need a file to inspect. Deleting
a remote branch does not count as deleting the files on it.

For a new remote ref, Lefthook compares the pushed commit with the remote's
default branch when its local tracking ref is available. If the comparison base
is unavailable, it uses all files in the pushed tree. Running
`lefthook run pre-push` without Git arguments keeps the current-branch fallback.

Commands still run in the current working tree; Lefthook does not check out the
pushed refs. Paths from another branch may therefore be absent locally.

A command with `use_stdin: true` and no file templates or file filters also runs
when the pushed refs have no file changes, including deletion-only pushes. It
receives the original ref-update lines so it can guard remote branch deletion.
Explicit file templates and filters retain their normal file-based skipping.


```yml
# lefthook.yml

pre-push:
  commands:
    eslint:
      glob: "*.{js,ts,jsx,tsx}"
      run: yarn eslint {push_files}
```

#### `{all_files}`

Simply run `bundle exec rubocop` on all files with `.rb` extension excluding `application.rb` and `routes.rb` files.

::: callout info Note
`--force-exclusion` will apply `Exclude` configuration setting of Rubocop
:::

```yml
# lefthook.yml

pre-commit:
  commands:
    rubocop:
      tags:
        - backend
        - style
      glob: "*.rb"
      exclude:
        - config/application.rb
        - config/routes.rb
      run: bundle exec rubocop --force-exclusion -- {all_files}
```

#### `{cmd}`

```yml
# lefthook.yml

pre-commit:
  commands:
    lint:
      run: yarn lint
  scripts:
    "good_job.js":
      runner: node
```

You can wrap it in docker runner locally:

```yml
# lefthook-local.yml

pre-commit:
  commands:
    lint:
      run: docker run -it --rm <container_id_or_name> {cmd}
  scripts:
    "good_job.js":
      runner: docker run -it --rm <container_id_or_name> {cmd}
```

#### Git arguments

Prevent commits from containing multiple sign-offs.

```yml
# lefthook.yml

# Note: commit-msg hook takes a single parameter,
#       the name of the file that holds the proposed commit log message.
# Source: https://git-scm.com/docs/githooks#_commit_msg
commit-msg:
  commands:
    multiple-sign-off:
      run: 'test $(grep -c "^Signed-off-by: " {1}) -lt 2'
```

#### Rubocop

If using `{all_files}` with RuboCop, it will ignore RuboCop's `Exclude` configuration setting. To avoid this, pass `--force-exclusion`.

#### Quotes

Lefthook quotes each file name for the shell where needed (with single quotes `'`), so you don't need to quote the shorthand yourself. If the shorthand is wrapped in double quotes `"` or single quotes `'`, lefthook removes those quotes and substitutes the files the same way as for the bare shorthand:

```yml
# lefthook.yml

pre-commit:
  commands:
    lint:
      glob: "*.js"
      # Will quote where needed with single quotes
      run: yarn eslint {staged_files} # will run `yarn eslint file1.js file2.js '[strange name].js'`
    test:
      glob: "*.{spec.js}"
      # Surrounding quotes are dropped, the result is the same as without them
      run: yarn test "{staged_files}" # will run `yarn test file1.spec.js file2.spec.js '[strange name].spec.js'`
```

#### Scripts

```yml
# lefthook.yml

pre-commit:
  jobs:
    - name: a whole script in a run
      run: |
        for file in $(ls .); do
          yarn lint $file
        done
```
