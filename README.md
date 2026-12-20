# Warden

**A deny-by-default sandbox for AI agents, MCP servers, and local AI tools.**

Stop AI tools from accessing files, secrets, or network hosts you did not
approve. Warden turns broad user permissions into a small, reviewable policy.

[Website](https://warden.blog) · [Documentation](https://warden.blog/docs) ·
[npm](https://www.npmjs.com/package/warden-sandbox-cli) · [License](LICENSE)

[![npm version](https://img.shields.io/npm/v/warden-sandbox-cli?style=flat-square)](https://www.npmjs.com/package/warden-sandbox-cli)
[![CI](https://img.shields.io/github/actions/workflow/status/Prof-bilal/Warden/ci.yml?branch=main&style=flat-square)](https://github.com/Prof-bilal/Warden/actions/workflows/ci.yml)
[![license](https://img.shields.io/badge/license-MIT-blue?style=flat-square)](LICENSE)

> Warden is pre-1.0 security software. The current preview is
> `0.2.0-beta.13`. Read the [security model and
> limitations](https://warden.blog/docs/security) before protecting sensitive
> workloads, and verify native enforcement on the machine where you deploy.

## See the boundary

```text
AI tool → ./project              ✅ allowed
AI tool → .env                   ❌ denied
AI tool → ~/.ssh/id_rsa          ❌ denied
AI tool → api.github.com         ✅ allowed when declared
AI tool → evil.example.com       ❌ denied
```

The exact result depends on the policy and backend. Warden refuses to run when
it cannot establish the requested sandbox instead of silently running without
protection.

## Install

```bash
npm install -g warden-sandbox-cli@beta
warden doctor
```

`@beta` tracks the 2.0 preview. Pin the exact release with
`npm install -g warden-sandbox-cli@0.2.0-beta.13`.

`warden doctor` checks whether the selected backend and its required primitives
are ready. For release downloads, source builds, and per-OS prerequisites, see
the [installation guide](https://warden.blog/docs/install).

## Quickstart

On Linux, no policy file is required for the reviewed Filesystem server:

```bash
warden run npx @modelcontextprotocol/server-filesystem ./shared
```

The data directory is read-only, secret-file protection is on, and the running
server gets no network grant.

For any other server, observe it, generate a starter policy, review it, then run:

```bash
warden trace -- npx your-server
warden init
warden run --policy policy.yaml -- npx your-server
```

Tracing is intentionally unsandboxed. Use disposable data and fake credentials,
then narrow the generated policy before running it.

## What Warden controls

- **Files:** grant selected paths read or write access.
- **Secrets:** forward only named environment variables, or hide selected values
  from an agent workspace.
- **Network:** allow only declared hosts through Warden's policy-aware path.
- **Processes:** run the child process tree inside the selected sandbox, with
  memory and timeout supervision where the backend supports it.

## New in the 2.0 preview

| Command | What it adds |
|---|---|
| `warden run` | Zero-config reviewed Filesystem launcher, plus policy-based runs |
| `warden wrap` / `unwrap` | Reversible sandboxed launcher in an existing MCP client entry, with preview and undo |
| `warden inventory` | Lists configured stdio clients as direct, wrapped/unverified, or drifted |
| `warden connect` | Filtered stdio MCP bridge with exact tool, resource, and prompt rules |
| `warden serve` | Authenticated Streamable HTTP MCP gateway over a bounded 2025-11-25 subset |
| `warden agent` | Sanitized project copy for coding agents, with hidden fields and a reviewed apply step |
| `warden mcp pin` | Hides a changed MCP tool definition until you accept the new hash |
| `warden guard` | Reviews package metadata and installs npm/PyPI releases inside a sandbox |
| `warden migrate` / `policy-diff` | Previews schema v2 changes and permission deltas before upgrading |
| `warden k8s` | Renders Docker flags or Kubernetes manifests from the same policy |

Gateway and bridge commands are separate from the legacy `proxy` listener. The
agent workspace supports dotenv, JSON, YAML, and TOML redaction; the gateway
requires one reviewed policy per instance and does not sandbox remote provider
processes.

## A small policy

```yaml
filesystem:
  read:
    - ./project

network:
  allow:
    - api.github.com

env:
  allow:
    - GITHUB_TOKEN
```

Anything not listed is not an implicit permission. The full
[policy reference](https://warden.blog/docs/schema) covers write grants, limits,
temporary grants, Install Guard settings, and platform differences.

## Protect an AI coding agent

When an agent needs to edit code near credentials, use a sanitized workspace:

```bash
warden agent --policy agent-policy.yaml -- claude
```

Warden creates a temporary project projection. Selected environment values and
file fields become placeholders. The agent edits the surrounding code, then
Warden shows a sanitized diff and requires approval before applying changes to
the real project. See the
[agent workspace guide](https://warden.blog/docs/agent-workspace).

## Evidence and platforms

The MCP compatibility matrix classifies 18 servers: **14 pass**, **2
conditional**, and **2 documented failures**. These are fixture
classifications, not a guarantee for every upstream service or configuration.

Last recorded preview CI results (beta.12):

- **Linux:** native containment and the sanitized workspace check passed.
- **macOS:** native containment, MCP gateway lifecycle, and Seatbelt integration
  passed.
- **Windows:** native containment passed; the WFP gateway smoke test was skipped
  because the hosted runner could not open an engine session.
- **Docker:** not run in beta.12; the last recorded pass is the October 14,
  2026 Linux-host proof.

Hosted CI cannot reproduce every local WFP or elevation condition. Verify
enforcement on your target machine with `warden doctor --prove`. See
[test proof](https://warden.blog/docs/proof),
[platform support](https://warden.blog/docs/testing-platforms), and the
[security review](https://warden.blog/docs/security).

## Documentation

- [Quickstart](https://warden.blog/docs/quickstart)
- [Installation](https://warden.blog/docs/install)
- [Write a policy](https://warden.blog/docs/write-policy)
- [CLI reference](https://warden.blog/docs/cli)
- [MCP gateway](https://warden.blog/docs/mcp-gateway)
- [Connect an MCP client](https://warden.blog/docs/ecosystem-setup)
- [AI agent workspace](https://warden.blog/docs/agent-workspace)
- [Policy reference](https://warden.blog/docs/schema)
- [Compatibility](https://warden.blog/docs/compatibility)
- [Security model](https://warden.blog/docs/security)
- [Architecture](https://warden.blog/docs/architecture)
- [Containers and Kubernetes](https://warden.blog/docs/container-k8s)
- [Contributing](CONTRIBUTING.md)

## Contributing

Contributions are welcome, especially platform evidence, escape tests, policy
fixtures, documentation, and reproducible bug reports. Start with
[CONTRIBUTING.md](CONTRIBUTING.md). Report security issues through
[SECURITY.md](SECURITY.md).

Warden is released under the [MIT License](LICENSE).
