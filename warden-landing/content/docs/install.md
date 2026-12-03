# How to Install Warden

Install the `warden` CLI by npm, a GitHub release, or a source build. The npm
wrapper and release download use the published binary for your platform. There
is no Homebrew tap yet.

## npm (recommended)

The quickstarts use the 2.0 preview. As of `0.2.0-beta.12`, npm's `beta` tag
tracks the preview while `latest` still points at `0.1.16`:

```bash
npm install -g warden-sandbox-cli@beta
warden --version
```

The first run downloads the matching platform binary from GitHub and caches it in
`~/.cache/warden/<version>/`. `warden update` verifies the published
`SHA256SUMS`. An older install without `warden update` can be replaced with the
same npm command. A local install works through `npx warden`.

## GitHub release

Download the binary and checksum from the
[beta.12 release](https://github.com/Prof-bilal/Warden/releases/tag/v0.2.0-beta.12):

```bash
release=https://github.com/Prof-bilal/Warden/releases/download/v0.2.0-beta.12
curl -fLO "$release/warden-linux-amd64" &&
  curl -fLO "$release/SHA256SUMS" &&
  sha256sum -c SHA256SUMS --ignore-missing &&
  chmod +x warden-linux-amd64 && ./warden-linux-amd64 --version
```

After it prints `warden version 0.2.0-beta.12`, install it:

```bash
sudo install -m 0755 warden-linux-amd64 /usr/local/bin/warden
```

## Build from source

Requires Go 1.26 or newer:

```bash
git clone --branch v0.2.0-beta.12 https://github.com/Prof-bilal/Warden.git
cd Warden/warden-starter/warden
go build -o warden ./cmd/warden
./warden --version
```

## Check the machine

```bash
warden doctor
```

A **NOT READY** status names the missing item; fix it before running anything.

| OS | Needs | Check |
|---|---|---|
| Linux | `bwrap` and `strace` | `command -v bwrap strace` |
| Linux without bwrap | Docker daemon (fallback) | `docker info` |
| macOS | `sandbox-exec`, or Docker as fallback | `command -v sandbox-exec` |
| Windows | AppContainer (Windows 10+) | Built in |
| Other | Docker daemon | `docker info` |

Linux requires `strace` for file and network auditing on every `run` and for
`trace`. Without it, `run` refuses to start. Docker does not need it.

```bash
sudo apt install bubblewrap strace      # Debian/Ubuntu
sudo dnf install bubblewrap strace      # Fedora
sudo pacman -S bubblewrap strace        # Arch
```

If no backend is available, Warden refuses to run and never falls back to an
unsandboxed process. See the
[FAQ](faq.md#warden-run-refuses-to-start).

## Confirm

Run `warden doctor` again; it should say **READY**. Then continue with the
[Quickstart](quickstart.md).
