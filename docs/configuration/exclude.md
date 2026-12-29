---
title: "exclude"
---

# `exclude`

This option allows to setup a list of globs for files to be excluded in files template.

::: callout info Note
The glob patterns used in `exclude` are affected by the [`glob_matcher`](./glob_matcher.md) setting. See the glob_matcher documentation for details on how `**` patterns behave.
:::

#### Example

Run Rubocop on staged files with `.rb` extension except for `application.rb`, `routes.rb`, `rails_helper.rb`, and all Ruby files in `config/initializers/`.

```yml
# lefthook.yml

pre-commit:
  jobs:
    - name: lint
      glob: "*.rb"
      exclude:
        - config/routes.rb
        - config/application.rb
        - config/initializers/*.rb
        - spec/rails_helper.rb
      run: bundle exec rubocop --force-exclusion -- {staged_files}
```

Without a file template in [`run`](./run.md), Lefthook applies `exclude` to staged paths for `pre-commit` and to changed paths in the pushed refs for `pre-push`. Unless the job uses `file_types`, paths deleted by pushed commits count for this check even though `{push_files}` omits them. If no paths remain, Lefthook skips the command.

```yml
# lefthook.yml

pre-commit:
  exclude:
    - "*/application.rb"
  jobs:
    - name: lint
      run: bundle exec rubocop # will skip if only application.rb was staged
```
