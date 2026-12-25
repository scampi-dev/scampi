---
title: Environment variables
linkTitle: Environment
weight: 4
description: Environment variables scampi reads.
type: docs
---

scampi reads a handful of environment variables. All of them are
optional: when one is unset, scampi falls back to the default described
below.

## Age identity

`scampi secrets` and `secrets.from_age` need an age identity to decrypt
secrets. They resolve one in this order:

| Variable              | Meaning                                                 |
| --------------------- | ------------------------------------------------------- |
| `SCAMPI_AGE_KEY`      | Raw age private key, as a string. Wins over a key file. |
| `SCAMPI_AGE_KEY_FILE` | Path to a file containing the age private key.          |

When neither is set, scampi reads `~/.config/scampi/age.key`
(`$XDG_CONFIG_HOME/scampi/age.key` when `XDG_CONFIG_HOME` is set).
`scampi secrets init` creates that key file.

`SCAMPI_AGE_KEY` is the convenient option for CI or one-off shells; the
key file is easier to keep around without leaking the key into your
shell history.

## Secrets file

| Variable              | Meaning                                                                                                                    |
| --------------------- | -------------------------------------------------------------------------------------------------------------------------- |
| `SCAMPI_SECRETS_FILE` | Default path to the age-encrypted secrets JSON file used by `scampi secrets` commands. The `--file` flag takes precedence. |

When unset, scampi looks for `secrets.age.json`, then
`secrets.file.json`, in the current directory.

## Output

| Variable          | Meaning                                                                                                                                  |
| ----------------- | ---------------------------------------------------------------------------------------------------------------------------------------- |
| `SCAMPI_DIFFTOOL` | Diff tool run by `scampi inspect --diff`. Falls back to `DIFFTOOL`, then `EDITOR`, then `diff`. Split on whitespace, so `nvim -d` works. |
| `COLUMNS`         | Overrides terminal width detection. Must be a positive integer; anything else is ignored. Handy when output is piped.                    |
