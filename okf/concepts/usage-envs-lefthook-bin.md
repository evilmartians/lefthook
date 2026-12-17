---
type: concept
title: LEFTHOOK_BIN
source: "https://lefthook.dev/usage/envs/LEFTHOOK_BIN/"
path: /usage/envs/LEFTHOOK_BIN/
updated: 2026-12-17
okf:
  generated_by: "@docmd/plugin-okf"
  generated_at: "2026-12-17T12:16:59.195Z"
---
---
title: "LEFTHOOK_BIN"
---

## `LEFTHOOK_BIN`

Set `LEFTHOOK_BIN` to a location where lefthook is installed to use that instead of trying to detect from the it the PATH or from a package manager.

Useful for cases when:

- lefthook is installed multiple ways, and you want to be explicit about which one is used (example: installed through homebrew, but also is in Gemfile but you are using a ruby version manager like rbenv that prepends it to the path)
- debugging and/or developing lefthook

Lefthook also sets `LEFTHOOK_BIN` for every job command to the path of the running binary, unless it is already set. In addition, if the binary is named `lefthook`, its directory is appended to `PATH` of the job command. This way, nested calls like `run: lefthook validate` work when Git runs a hook with a stripped `PATH`.
