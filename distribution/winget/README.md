# WinGet manifest draft

This directory documents the draft for the beta.12 release. WinGet's community
submission is intentionally deferred until stable `v0.2.0` is published and
tested: create exactly one three-file manifest set for that stable version and
submit only those manifest files in its PR.

Verified beta.12 Windows x64 installer URL:

`https://github.com/Prof-bilal/Warden/releases/download/v0.2.0-beta.12/warden-windows-amd64.exe`

SHA256 (from the release's `SHA256SUMS`):

`8a1db9f640c4e79ed0972d02acb60fc637a3c4e91da5ceff7e0309089b3d1eb7`

Before submission, confirm the stable asset is a supported portable installer,
test it on Windows, create the version/installer/locale YAML files, and run
`winget validate --manifest <directory>`. Warden needs an elevated shell for
Windows WFP egress filtering; the package install itself must not imply that
elevation has been granted.
