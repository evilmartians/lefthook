---
title: "run"
---

# `run`

This is a mandatory option for a command, which specifies the actual command to be run using the `sh` shell.

#### Supported templates

You can use these templates in a job's `run` or [`args`](./args.md). You can also define [custom templates](./templates.md).

| Template | Value |
| --- | --- |
| `{files}` | Paths returned by the [`files`](./files.md) command |
| `{staged_files}` | Paths staged for commit, excluding deleted files |
| `{push_files}` | Paths changed relative to the push target or remote default branch, falling back to files in `HEAD` |
| `{all_files}` | Paths of tracked files present in the working tree |
| `{0}` | All Git hook arguments, each passed separately |
| `{1}`, `{2}`, … | Individual Git hook arguments, numbered from 1 |
| `{lefthook_job_name}` | The name of the current job, command, or script |

Lefthook rejects a `run` value that contains both `{staged_files}` and `{push_files}`.

Lefthook shell-escapes each path and Git hook argument, so a value with spaces stays a single argument. You can use `{1}` without shell quotes. Lefthook removes surrounding quotes from `"{1}"` and `'{1}'`, just as it does for file templates.

When overriding a job's `run`, use [`{cmd}`](#run-cmd) to include the original command. Lefthook replaces `{cmd}` when merging configurations.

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

To run tests in verbose mode locally, override the job with the same name in `lefthook-local.yml`. Quote the whole YAML value when it starts with `{`.

```yml
# lefthook.yml

pre-commit:
  jobs:
    - name: test
      run: go test ./...
```

```yml
# lefthook-local.yml

pre-commit:
  jobs:
    - name: test
      run: "{cmd} -v" # Runs go test ./... -v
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
