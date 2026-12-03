# Manual policy quickstart

Use this when you want to define permissions yourself. For a no-YAML start, use
[zero-config](zero-config.md); for approved offline tasks on Linux, see
[Autopilot](autopilot.md).

This example uses Linux and `/bin/cat`. Install Warden and confirm
`warden doctor` says **READY** first ([Install](install.md)).

## 1. Make a test folder

```bash
mkdir -p warden-test/data && cd warden-test
echo "hello from data" > data/notes.txt
echo "top secret" > secret.txt
```

`data/notes.txt` will be allowed; `secret.txt` will not.

## 2. Write a policy

Save as `policy.yaml`:

```yaml
command: ["/bin/cat", "./data/notes.txt"]
filesystem:
  read: ["./data"]
  write: []
network:
  allow: []
env:
  allow: []
```

`command` names the program. `filesystem.read` is the only visible folder. Empty
network and env lists mean no network and no environment. Relative paths resolve
from the policy file's directory.

## 3. Run it

```bash
warden run --policy ./policy.yaml
```

```text
hello from data
```

## 4. Watch the sandbox deny a file

Change `command` to:

```yaml
command: ["/bin/cat", "./secret.txt"]
```

Run again:

```bash
warden run --policy ./policy.yaml
```

```text
cat: ./secret.txt: No such file or directory
```

The file is not merely permission-denied — it is not mounted inside the sandbox.
Change the command back when done.

## 5. Check the audit log

```bash
warden logs --tail 5
```

Look for the file decision with `"allowed":false`. Audit coverage depends on the
backend ([Security](security.md)).

## Next steps

- **Your own server:** set `command` to its launch command, using an absolute
  path, and add only the folders, hosts, and env names it needs.
- **Unknown needs:** `warden trace -- <command>` records access, then `warden init`
  writes a draft. Review it before use.
- **Examples:** [tested policies](examples.md) and [compatibility](compatibility.md).
- **Agents:** [Protect an AI coding agent](agent-workspace.md).
