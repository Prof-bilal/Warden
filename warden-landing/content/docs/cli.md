# Warden CLI Reference

Commands, flags, and exit codes below match `cmd/warden`. Running `warden` with
no subcommand prints usage and exits 1. Run `warden help <command>` for the full
flag list.

## Commands by task

| Task | Commands |
|---|---|
| Run and inspect | `run`, `trace`, `init`, `learn`, `doctor`, `logs`, `version`, `update`, `help` |
| Policies | `grant`, `validate`, `migrate`, `policy-diff`, `report` |
| MCP clients | `add`, `wrap`, `unwrap`, `clients`, `inventory`, `packs`, `hook` |
| Gateway and proxy | `gateway`, `stop`, `proxy`, `connect`, `serve`, `mcp` |
| Workspace | `agent` |
| Packaging | `guard`, `k8s`, `creator` |

The commands used most often:

| Command | What it does |
|---|---|
| `warden run` | Runs a command inside the sandbox |
| `warden doctor` | Checks whether this machine can enforce a sandbox |
| `warden wrap` | Previews or applies a sandboxed launcher in a client config |
| `warden trace -- <cmd>` | Records what a command touches, unsandboxed |
| `warden init` | Writes a draft `policy.yaml` from a trace |
| `warden logs` | Shows allowed and blocked accesses |
| `warden grant` | Reviews one host or filesystem read grant |
| `warden guard` | Reviews and installs an npm or PyPI release in a sandbox |
| `warden agent` | Lets a coding agent edit a sanitized copy of a project |
| `warden learn` | Observes a Linux sandbox and reviews a starter policy |

## `warden run`

```bash
warden run [--policy <file>] [--backend auto|linux|seatbelt|windows|docker]
           [--dry-run] [--approve] [--approve-timeout <dur>] -- <command...>
```

The backend is auto-detected: native first, Docker fallback, and fail-closed
when neither is available.

| Flag | Meaning |
|---|---|
| `--policy <file>` | Use this policy. Relative grants resolve from the policy file's directory. |
| `--dry-run` | Print the effective policy, its SHA-256, and the backend. Does not launch. |
| `--backend <name>` | Force a backend. Aliases: `bwrap` → linux; `macos`, `darwin`, `sandbox-exec` → seatbelt; `appcontainer`, `lowbox` → windows. Unavailable backends fail closed. |
| `--approve` | Prompt on the first out-of-policy access instead of failing. Network approvals apply live; filesystem approvals are saved to the policy and the server restarts. Requires a terminal. |
| `--approve-timeout <dur>` | Per-prompt timeout (`30s`, `2m`). Zero waits indefinitely; expiry denies. Requires `--approve`. |
| `-- <command...>` | Command to sandbox. The separator lets the command start with a flag-like token. |

**Policy lookup:** the explicit `--policy`, then `warden.yaml` in the working
directory, then a reviewed pack for the exact artifact version. With no matching
policy and no interactive terminal, the command exits before launching.

**Command resolution:** the CLI tail wins; otherwise the policy's `command:` is
used; otherwise the run fails with a usage error. Bare names are resolved via
`PATH` and fail closed when missing. Prefer absolute paths in checked-in
policies.

**Exit codes:** the sandboxed process's own exit code; `1` on runtime failure;
`2` on usage or policy errors.

When stderr is a TTY, `run` prints a compact summary of the loaded policy to
stderr; MCP stdio stays untouched. In CI, piped output, or with
`WARDEN_QUIET=1`, the summary is suppressed. The summary never invents grants.

## `warden trace`

Runs the command **unsandboxed** and records file and network access for `init`.
Prints the trace path on stderr and exits with the command's code.

```bash
warden trace -- node server.js
```

## `warden init`

Generates a conservative policy from a trace. Only successful observed accesses
become grants; runtime paths such as `/usr` and `/proc` are omitted. Never
overwrites an existing file.

```bash
warden init [--log <file>] [--output <file>] [-- <command...>]
```

| Flag | Meaning |
|---|---|
| `--log <file>` | Trace to read. Default: the latest trace. |
| `--output`, `-o <file>` | Output path. Default `policy.yaml`. |
| `-- <command...>` | Recorded into the policy's `command:` field. |

Review the draft before relying on it.

## `warden logs`

```bash
warden logs [--log <file>] [--tail <n> | -n <n>] [--follow | -f]
```

Reads the JSONL audit log at
`${XDG_STATE_HOME:-~/.local/state}/warden/audit.jsonl`. `--tail 0` prints
nothing; `--follow` polls for appended events and survives truncation. Add
`--explain` to identify a denied resource before granting it.

## `warden doctor`

```bash
warden doctor
warden doctor --prove
```

`doctor` probes the real backends, `strace` on Linux, the egress proxy, and the
policy engine, then prints `Status: READY` or `NOT READY` with the reason.

`--prove` runs the enforcement check: allowed fixture reads and writes must
succeed, while an SSH decoy read, outside write, network destination, and
environment sentinel must be blocked. Linux and macOS also check a proxy denial;
Windows uses a live loopback endpoint. Any failure exits 1.

| Exit | Meaning |
|---|---|
| `0` | Ready |
| `1` | NOT READY: backend or a required tool is missing |
| `2` | Usage error |

## `warden grant`

```bash
warden grant host docs.example.org --policy warden.yaml
warden grant path ./data/report.json --policy warden.yaml
```

Previews one exact host or read grant and asks for approval. Some grants still
require direct policy review; see [Security](security.md).

## `warden learn`

Linux only. Observes a command with a scratch home, the project read-only with
secret-file protection, and egress blocked.

```bash
warden learn --output ./warden.learned.yaml -- ./my-command
```

Review proposed file reads one at a time; requested hosts appear separately.
On confirmation Warden writes the policy, a report, and the policy digest. Pass
that digest to `warden run --policy-sha256`.

## `warden guard`

```bash
warden guard npm install is-number@7.0.0 --output ./reviewed-npm
warden guard pip install idna==3.10 --output ./reviewed-wheel
```

Reviews and installs a release in a sandbox. `--strict` blocks missing release
metadata. A version 2 policy can extend the cooldown or require strict checks.
See [Review Package Installs](install-guard.md).

## `warden add` (deprecated)

Deprecated in the 2.0 preview; it still works and emits a warning. For new
setups use `warden run` for the reviewed Filesystem server or `warden wrap` to
update an existing client entry. See [Migrate to 2.0](migration.md).

## `warden gateway`

```bash
warden gateway init --config <file> --policies <dir>
warden gateway run --config <file> --policies <dir> --server <name> -- <args...>
warden gateway wrap --config <file> --policies <dir> [--output <file>]
warden gateway list --config <file> [--policies <dir>]
```

`init` writes one deny-by-default policy per local stdio server and never
overwrites. Remote servers are skipped. `wrap` rewrites stdio commands to launch
through `warden run --policy ...`. Supports Claude-style `mcpServers` JSON and
the `upstreams` / `backends` YAML shapes.

## Exit codes

| Code | Meaning |
|---|---|
| `0` | Success |
| other | For `run` and `trace`: the child process's exit code |
| `1` | Runtime failure: backend unavailable, enforcement error, exhausted approval restarts |
| `2` | Usage or policy error |

## Terminal behavior

- `NO_COLOR=1` or `TERM=dumb` disables color.
- `WARDEN_NO_UNICODE=1` replaces check marks with plain text.
- `WARDEN_NO_FIRST_RUN=1` hides the first-run welcome (never shown in CI or by `run`).
- If no backend is available, `run` stops and never executes the program
  unsandboxed. See [Troubleshooting](faq.md#warden-run-refuses-to-start).
