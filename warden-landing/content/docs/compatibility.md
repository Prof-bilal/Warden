# MCP Server Compatibility

Will Warden work with your MCP server? Every verdict below has a permanent
fixture under [`testdata/compat/`](https://github.com/Prof-bilal/Warden/tree/main/warden-starter/warden/testdata/compat),
enforced by `go test ./internal/compat/`. A future change cannot silently break
a server that used to pass.

- ✅ **Pass** — works with the linked policy as written.
- ⚠️ **Conditional** — works once you add the deployment-specific grants noted.
- ❌ **Fail** — cannot be sandboxed today; the reason says whether that is a
  Warden bug, a policy-schema gap, or inherent to the server.

**Totals: 14 pass · 2 conditional · 2 fail.**

## Matrix

### ✅ Pass (14)

- [Filesystem](policy-filesystem.md) — `@modelcontextprotocol/server-filesystem`
- [GitHub](policy-github.md) — `@modelcontextprotocol/server-github`
- [Slack](policy-slack.md) — `@modelcontextprotocol/server-slack`
- [PostgreSQL](policy-postgres.md) — `@modelcontextprotocol/server-postgres`
- [SQLite](policy-sqlite.md) — `@modelcontextprotocol/server-sqlite`
- [Brave Search](policy-brave.md) — `@modelcontextprotocol/server-brave-search`
- [Google Drive](policy-gdrive.md) — `@modelcontextprotocol/server-gdrive`
- Git — `@modelcontextprotocol/server-git`
- Memory — `@modelcontextprotocol/server-memory`
- Time — `@modelcontextprotocol/server-time`
- Sequential Thinking — `@modelcontextprotocol/server-sequential-thinking`
- [Notion](policy-notion.md) — `notion-mcp`
- Linear — `linear-mcp`
- Tavily search — `tavily-mcp`

### ⚠️ Conditional (2)

- Fetch — `@modelcontextprotocol/server-fetch` (one host per deployment)
- Kubernetes — `kubernetes-mcp` (cluster host and kubeconfig per deployment)

### ❌ Fail (2)

- Docker — `docker-mcp` (inherent: needs the daemon socket)
- Playwright — `playwright-mcp` (schema gap: arbitrary domains and browser IPC)

## What each server gets

Every fixture starts from deny-by-default. No network or env is granted unless
listed.

- **Filesystem** — read `./data`.
- **GitHub** — read `./data/cache`, write `./data/output`; network `api.github.com`; env `GITHUB_TOKEN`, `HOME`.
- **Slack** — write `./data/cache`; network `slack.com`, `api.slack.com`; env `SLACK_BOT_TOKEN`, `SLACK_TEAM_ID`, `HOME`.
- **PostgreSQL** — read `./config/.pgpass`, `./config/.postgresql`; network `localhost`, `db.internal.example.com`; env `PG*` names, `HOME`.
- **SQLite** — write `./data`, the whole directory, because WAL and journal files sit beside the database.
- **Brave Search** — write `./data/cache`; network `api.search.brave.com`; env `BRAVE_API_KEY`, `HOME`.
- **Google Drive** — read `./config/credentials.json`, write `./data/cache`; network `www.googleapis.com`, `oauth2.googleapis.com`, `drive.google.com`; env `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, `HOME`.
- **Git** — write `./data/repo`.
- **Memory** — write `./data`.
- **Time, Sequential Thinking** — no grants at all.
- **Notion** — write `./data/cache`; network `api.notion.com`; env `NOTION_API_KEY`, `HOME`.
- **Linear** — write `./data/cache`; network `api.linear.app`; env `LINEAR_API_KEY`, `HOME`.
- **Tavily** — write `./data/cache`; network `api.tavily.com`; env `TAVILY_API_KEY`, `HOME`.
- **Fetch** — write `./data/cache`; one host per deployment (`example.com` in the fixture).
- **Kubernetes** — read `./config/kubeconfig`; the cluster API host differs per deployment; env `KUBECONFIG`, `HOME`.
- **Docker** — read `./data`. The daemon socket is deliberately absent.
- **Playwright** — write `./data/profile`; placeholder host `example.com`; env `PLAYWRIGHT_BROWSERS_PATH`, `HOME`.

Keep the fixture's `limits` as a starting point, then measure your own
workload. Copy a policy from [Example policies](examples.md); the exact YAML
for every row is in the fixture directory above.

## Why the non-passes fail

**Fixed Warden bugs.** Slack listed the same cache path in `read` and `write`;
`policy.Normalize` now coalesces that to a single write grant. Bare
`npx`/`uvx`/`node` commands were rejected; `warden run` now resolves them via
`PATH` and still fails closed when missing.

**Schema gaps.** `network.allow` accepts a single leading wildcard
(`*.example.com`) but not a bare `*`. There is no grant for Unix sockets, which
is why the Docker daemon and browser IPC cannot be scoped.

**Inherent.** Docker needs `/var/run/docker.sock`, which is full host control;
no scoped grant keeps both function and isolation. Fetch takes arbitrary
user-supplied URLs, so only a per-deployment host list is honest. Kubernetes
needs a cluster host and kubeconfig that differ per deployment. Playwright
combines arbitrary domains with browser IPC and nested sandboxes.

## Try it yourself

```bash
# Copy the fixture closest to your server and point command at your install
cp testdata/compat/github/policy.yaml ./policy.yaml
warden run --policy ./policy.yaml

# Unsure what your server touches? Trace first, then generate
warden trace -- /usr/bin/node ./server/dist/index.js
warden init
warden logs --tail 20
```

Found friction? File a compatibility report through the
[beta program](beta.md#filing-a-compatibility-report); that is what the beta is
collecting.
