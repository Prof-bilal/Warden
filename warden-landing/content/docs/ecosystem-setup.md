# Policy packs and reversible MCP setup

Install the [2.0 preview CLI](install.md) first. The [setup wizard](/setup)
generates commands you run locally.

- **New server:** use `warden run` with the
  [reviewed Filesystem launcher](zero-config.md), or the
  [manual policy quickstart](quickstart.md) for a custom launcher.
- **Existing server:** review its policy, then `warden wrap` to preview the
  client change. Apply and undo are paired commands.

## Prepare a profile

```bash
warden packs list
warden packs show filesystem
warden packs prepare filesystem --output /absolute/new-runtime --backend linux
warden packs generate filesystem --runtime /absolute/prepared-server \
  --path /absolute/selected-data --output /absolute/filesystem.yaml
```

Profiles cover filesystem, local Git, memory, maintained GitHub, Brave Search,
and Context7. All are **candidates** until real upstream and denial tests pass;
release metadata does not attest your installed runtime.

For the four npm profiles, `packs prepare` runs the trusted installer inside the
selected sandbox with egress limited to `registry.npmjs.org`, install scripts
disabled, and a dedicated home/cache. Output must be a new directory. Review the
resulting lockfile and integrity metadata. Git/Python and GitHub's native binary
need separate preparation; runtime policies never grant registries.

Generation writes an owner-only policy and `.pack.json` metadata with a policy
hash. It refuses existing outputs, whole-home/root grants, and memory storage
that contains the runtime. Runtime is readable; filesystem/Git data is read-only;
memory storage is writable (set `MEMORY_FILE_PATH` inside it). GitHub needs its
native binary, `--read-only`, restricted credentials, and verified proxy
behavior. Hostname rules alone do not block API mutations.

## Preview an existing server

```bash
warden clients
warden wrap --client cursor --scope project --server filesystem \
  --policy /absolute/filesystem.yaml --dry-run
```

`--server` names an existing config entry. Only `command` and `args` change;
env references, cwd, trust, approvals, timeouts, and unknown fields stay intact.
Nothing is installed. Preview writes nothing, starts nothing, and omits command
arguments and env values.

For a generated npm profile, add `--use-policy-command` to replace an old
npx/online launcher with the prepared command. Without it the original launcher
is preserved and must already point at the prepared runtime.

| Adapter | Config |
|---|---|
| `claude-desktop` | Desktop JSON; other paths via `--config` |
| `claude-code` | Project `.mcp.json` or user `.claude.json` |
| `cursor` | Project/user `.cursor/mcp.json` |
| `codex` | `.codex/config.toml` with explicit `[mcp_servers.NAME]` tables |
| `vscode` | Project `.vscode/mcp.json` (JSONC) |
| `gemini` | `.gemini/settings.json` |
| `generic` | Explicit JSON with `mcpServers` or `servers` |

Claude Code nested/managed/plugin sources are not discovered. Codex inline or
dotted launchers are refused. Host versions are not detected; these adapters are
fixture-tested, not live host certifications.

Comments outside edited values survive. Duplicate JSON keys, malformed configs,
remote entries, nested wrappers, and config symlinks are refused.

## Apply, verify, undo

```bash
warden wrap --client cursor --scope project --server filesystem \
  --policy /absolute/filesystem.yaml --yes
warden inventory --client cursor --scope project
warden unwrap --client cursor --scope project --server filesystem --dry-run
warden unwrap --client cursor --scope project --server filesystem --yes
```

Apply runs an inert Warden probe in the real sandbox before writing. It never
starts the target for readiness and never retries unsandboxed. Failed readiness
leaves the config unchanged. Use `--warden-bin` for another installation.

Backups and undo records live in Warden's private config storage (`warden/setup`
under the OS user config directory), outside project data. They may contain
secrets. Set an absolute `WARDEN_SETUP_STATE_DIR` for isolated deployments;
setup refuses grants inside that storage. Writes use same-directory temp files
and an exclusive lock, but external editors can race the final rename — close
them while applying. Backups are kept after undo.

Repeated unchanged wraps are a no-op. Generated launchers pin the policy
SHA-256; `warden run` refuses a changed policy. Review grant updates before
wrapping again. Undo restores original bytes when unchanged, or only the
launcher if other fields changed; a changed managed launcher produces a safe
conflict. `--output /absolute/export.json` exports without mutating the source.

## Verify manually

Restart the host, then:

1. Discover the server and complete an allowed task with test data.
2. Attempt a read outside the granted data and runtime paths.
3. For read-only profiles, attempt a write and confirm denial.
4. For API profiles, test the permitted API and a denied host.
5. Check `warden logs`; record host, OS, backend, Warden and upstream versions,
   policy hash, date, and scope.

Setup does not negotiate MCP or roll back a failed host connection; use undo.
`inventory` reports local stdio entries as direct, unverified, or drifted; it
does not discover inherited, plugin, or remote connections.
