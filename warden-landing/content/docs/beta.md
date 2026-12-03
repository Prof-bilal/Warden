# External Beta Program

The compatibility matrix proves Warden works for servers and policies we chose.
The beta answers a different question: **can someone who did not design the
schema use it on their own server?**

## Goal

5–10 MCP server maintainers run their own servers under Warden and report where
the schema was unclear, what had to be traced twice, which access pattern had no
honest grant, and where they gave up. Reports are public GitHub issues.

## Join

1. Install Warden on Linux with `bwrap`, macOS with `sandbox-exec`, or anywhere
   with the Docker fallback. See [Install](install.md).
2. Trace your server once:
   ```bash
   warden trace -- <your-server-command>
   warden init
   ```
3. Review and tighten `policy.yaml`, then run it:
   ```bash
   warden run --policy ./policy.yaml
   ```
4. File one compatibility report per server.

## What to include

Use the repo's **Compatibility report** issue template
(`.github/ISSUE_TEMPLATE/compat_report.md`). Every report needs:

- server name and upstream repo/commit;
- host OS and backend (`--backend` value or `auto` resolution);
- verdict: works / works-with-hacks / blocked;
- the exact `policy.yaml` used (it contains env names, never values);
- one bullet per failure, classified as:
  - **Warden bug** — should work but does not;
  - **schema gap** — no honest grant expresses the need;
  - **inherent** — the server needs something sandboxing forbids by design;
- a friction narrative: what was confusing, what you tried, where the docs or
  schema failed.

## What maintainers do

- Reproduce with the reported policy; add passing servers to
  `testdata/compat/`, `matrix.yaml`, and [Compatibility](compatibility.md).
- Classify confirmed failures into the three classes above and update
  [`#why-the-non-passes-fail`](compatibility.md#why-the-non-passes-fail).
- Fix Warden bugs before schema gaps, and schema gaps before polish. Every fix
  ships with a regression test.
- Comment the outcome on the reporter's issue.

## Exit criteria

The beta is done when 5+ external reports are in, every reported failure is
classified, and the highest-impact gaps are fixed or explicitly scheduled. The
matrix then reflects real usage, not only fixtures written alongside the
backends.
