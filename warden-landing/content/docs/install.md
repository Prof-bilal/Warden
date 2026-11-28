# How to Install Warden

Pick one route to install the `warden` CLI. The npm wrapper and GitHub download use the published binary for your platform.

> **Note:** A Homebrew tap is not available yet.

## Choose how to install

### 1. npm (recommended)

The quickstarts use the 2.0 preview. As of `0.2.0-beta.12`, npm’s `beta` tag tracks that preview, while `latest` points to the earlier `0.1.16` release. Use `@beta` to follow the preview or `@0.2.0-beta.12` to install the exact release shown below. A global install puts `warden` on your `PATH`:

```bash
npm install -g warden-sandbox-cli@beta
warden --version
```

The first `warden` command downloads the binary for your platform from the matching GitHub Release. The download is cached in `~/.cache/warden/<version>/`, so later runs reuse it. `warden update` checks the published `SHA256SUMS` when it upgrades.

Installed from an older release that has no `warden update`? Upgrade with:

```bash
npm install -g warden-sandbox-cli@beta
```

A local (project) install puts `warden` only in that project, not on your global `PATH`. Use it with `npx warden --version` if you need that.

### 2. GitHub Release

Download the binary for your platform from [the beta.12 release](https://github.com/Prof-bilal/Warden/releases/tag/v0.2.0-beta.12), check it against the same release’s `SHA256SUMS`, and put it on your `PATH`. Linux x64 example:

```bash
release=https://github.com/Prof-bilal/Warden/releases/download/v0.2.0-beta.12
curl -fLO "$release/warden-linux-amd64" &&
  curl -fLO "$release/SHA256SUMS" &&
  sha256sum -c SHA256SUMS --ignore-missing &&
  chmod +x warden-linux-amd64 && ./warden-linux-amd64 --version
```

After the checksum passes and the binary prints `warden version 0.2.0-beta.12`, use `sudo install -m 0755 warden-linux-amd64 /usr/local/bin/warden` to put it on your `PATH`.

### 3. Build from source

You need **Go 1.26 or newer** to build beta.12:

```bash
git clone --branch v0.2.0-beta.12 https://github.com/Prof-bilal/Warden.git
cd Warden/warden-starter/warden
go build -o warden ./cmd/warden
./warden --version
```

## Check what your machine needs

Warden needs a sandbox tool from your operating system. Run this after installing:

```bash
warden doctor
```

It prints the sandbox status and whether this machine is ready. If it says **NOT READY**, fix the missing item it names before you run anything else.

### Per-OS prerequisites

| OS | What it needs | How to check |
|---|---|---|
| Linux | `bwrap` (bubblewrap) and `strace` | `command -v bwrap strace` |
| Linux without bwrap | Docker daemon. Warden falls back to `--backend docker` | `docker info` |
| macOS | `sandbox-exec` (included with macOS). Docker is the fallback | `command -v sandbox-exec` |
| Windows | AppContainer support (Windows 10 or newer) | Built in |
| Any other system | Docker daemon | `docker info` |

On Linux, `strace` is required for the native backend. Warden uses it for file and network auditing on every `warden run` and for `warden trace`. Without it, `warden run` refuses to start:

```
warden run: strace not found: required for complete file/network auditing on Linux
```

The Docker fallback does not need `strace`.

Install the Linux packages on common distros:

```bash
sudo apt install bubblewrap strace      # Debian/Ubuntu
sudo dnf install bubblewrap strace      # Fedora
sudo pacman -S bubblewrap strace        # Arch
```

If no sandbox backend is available, Warden refuses to run. It never falls back to running a program unsandboxed. See the [FAQ](faq.md#warden-run-refuses-to-start) if you hit that error.

## Confirm it works

Run the doctor check again:

```bash
warden doctor
```

You should see the sandbox status and **READY**. Then continue with the [Quickstart](quickstart.md), which walks through a first sandboxed run.
