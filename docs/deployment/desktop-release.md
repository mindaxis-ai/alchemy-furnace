# Desktop release

Desktop releases use one packaging chain locally and in GitHub Actions:

1. Next.js exports static assets for Go embedding.
2. `build-python-runtime.sh` builds a target-native, self-contained Python
   runtime and copies the engine source into it.
3. Wails builds the desktop app with release metadata injected through Go
   linker flags.
4. `ci-assemble.sh` installs the runtime, signs and packages the macOS bundle,
   or builds the Windows NSIS installer.
5. The release job gates every asset through `scripts/verify-release-assets.sh`
   (5 platform binaries, `checksums.txt`, `release-manifest.json`), creates a
   draft Release, re-verifies the assets downloaded from the draft, and only
   then publishes.

## Visible-name / technical-name contract

All user-visible product names are fixed as `炼丹炉`; all ASCII names that
scripts, the updater and existing user data depend on are fixed as
`AlchemyFurnace`. The static contract is enforced by
`scripts/tests/desktop-name-contract-test.sh` in CI and locally:

| Role | Name | Mutable? |
|------|------|----------|
| Display name (window title, installer, shortcuts, tray) | `炼丹炉` | no |
| Internal executable (`.exe` / macOS binary) | `AlchemyFurnace` | no |
| macOS DMG bundle (new installs) | `炼丹炉.app` | no |
| macOS update ZIP root directory | `AlchemyFurnace.app` | **never** — published updater versions hard-depend on it |
| Data directory (user config) | `AlchemyFurnace` | no (rename loses user data) |
| Bundle ID / single-instance lock | `com.alchemyfurnace.desktop` | no |
| Windows install dir | `%LOCALAPPDATA%\Programs\AlchemyFurnace` | no |
| Release assets (5 binaries) | `AlchemyFurnace-mac-arm64.dmg`, `AlchemyFurnace-mac-arm64.zip`, `AlchemyFurnace-mac-x64.dmg`, `AlchemyFurnace-mac-x64.zip`, `AlchemyFurnace-Setup.exe` | no |

The updater accepts both `炼丹炉.app` and legacy `AlchemyFurnace.app` as the
extracted ZIP root, but the release pipeline only ever publishes
`AlchemyFurnace.app` inside update ZIPs (`scripts/ci-assemble.sh` builds the
ZIP from a separate staging copy).

## Release integrity gate (draft flow)

The `Release desktop` workflow never publishes a Release directly. The release
aggregate job runs this gate:

1. `scripts/verify-release-assets.sh dist <version> --binaries-only` — checks
   that exactly the 5 platform assets exist, are non-empty, and contain no
   duplicate architecture.
2. Generates `checksums.txt` (SHA256 of the 5 binaries) and
   `release-manifest.json` (`version`, `tag`, build metadata, and per-asset
   `size`/`sha256`) inside the dist directory.
3. Re-runs `scripts/verify-release-assets.sh dist <version>` in full mode —
   missing/empty files, duplicate architectures, checksums mismatches, unknown
   files, or a manifest `version` that differs from the tag all fail the job.
4. Creates a **draft** Release (never `latest`) with only the whitelisted
   assets: the 5 binaries, `checksums.txt`, and `release-manifest.json`.
5. Downloads the draft assets to an empty directory
   (`gh release download`) and runs the same verifier against them, so the
   published bytes are proven identical to the verified bytes.
6. The workflow leaves the verified release as a draft. Run the
   [desktop functional baseline](../operations/desktop-release-baseline.md)
   against the draft packages and record the results before publishing.
   Publish a passing stable release with `gh release edit "$TAG" --draft=false --latest`.
   For a prerelease, omit `--latest`.

Any failure at any step keeps the Release a draft for inspection — it is never
published and never marked `latest`. A failing package job skips the release
job entirely (`needs` on the matrix job).

**Do not manually publish partial assets.** Uploading a subset of platform
binaries by hand bypasses the gate and breaks the updater for the missing
architectures; emergency releases must still go through the draft integrity
gate with all 5 assets verified.

Local usage of the verifier:

```bash
scripts/verify-release-assets.sh <dist-directory> <version> [--binaries-only]
```

`<version>` may be with or without a leading `v`; it is compared against the
`version` field of `release-manifest.json` after normalization.

## Platform acceptance (test matrix)

Before a Release Candidate may be promoted to `stable`, every platform in
`docs/deployment/desktop-platform-test-matrix.md` must be accepted (PASS) on a
real machine or VM: ARM Mac (DMG install, launch, engine readiness, home page,
Skill export, relaunch, ZIP update), Intel Mac (same flow, verified native
x86_64 — not an ARM binary running under Rosetta), Windows 10 x64 (install,
missing WebView2, launch, shortcuts, upgrade, uninstall) and Windows 11 x64
(install, launch, upgrade, uninstall). The matrix records OS build, CPU, asset
name, SHA256, result, screenshots and logs for every acceptance item.

**A Release Candidate must not be promoted to `stable` until every platform in
the matrix is accepted.** Missing or failing any platform keeps the Release a
draft.

### Tray background lifecycle acceptance

Close-to-tray must be accepted by hand on every platform before the RC is
promoted. Record the same PASS / 未执行-with-reason discipline as the matrix
above, and attach screenshots (Windows notification area, macOS menu bar in
light and dark mode).

Windows 10/11, in order:

| Step | Expected |
|------|----------|
| Launch (shortcut) | Main window appears; only one furnace icon in the notification area |
| Minimize | Goes to the taskbar (native behavior, not hidden) |
| Restore | Window comes back |
| Close window | Window hides to the tray — app stays running (no black console, no second process) |
| Tray → 打开炼丹炉 | Same window reappears (Unminimise + Show) |
| Close window again | Hides again; tray icon still there |
| Launch again via shortcut | Second instance activates the existing one; no second Go/Python process set (`Get-Process AlchemyFurnace,python \| Measure-Object`) |
| Tray → 退出炼丹炉 | App fully exits; tray icon gone; no `python.exe` left behind |

macOS arm64 and amd64 both run the same sequence, plus: toggle the menu bar
between light and dark — the furnace template icon must invert automatically
with no white box background; after sleep/wake the tray menu still opens.

Dock icon recovery (guarded by the `internal/dockreopen` fix — wails v2
lacks `applicationShouldHandleReopen:hasVisibleWindows:`, so this is not
native behavior): after Close window hides to the tray, clicking the Dock
icon must bring the main window back — not only the tray menu's
打开炼丹炉. Also verify ⌘M minimize → Dock click restores, and a visible
window → Dock click just activates (no-op).

Tray failure fallback: build a local package with `ALCHEMY_TRAY_DISABLE=1`
and close the window — the app must quit completely and leave no Python
process (release builds never set this variable; it only exercises the
degradation path). Explorer restart (or Finder relaunch) must restore the
tray icon — exactly one — without relaunching the app.

### Console-free Windows acceptance

Windows builds must never show a console window (black flash). The PE
Subsystem of the main executable must be `2` (Windows GUI), which
`scripts/verify-windows-package.ps1` enforces automatically, and the launch
paths below are accepted by hand on Windows 10/11:

| Launch entry | Main window appears | No console flash | Engine (Python) healthy |
|--------------|---------------------|------------------|--------------------------|
| Installer completion page (`Launch AlchemyFurnace` / 立即运行) | | | |
| Desktop shortcut `炼丹炉.lnk` | | | |
| Start menu shortcut `开始菜单\炼丹炉\炼丹炉.lnk` | | | |
| In-app update → auto-restart | | | |

Every cell must be PASS (or the entry itself 未执行 with reason) before the
RC is promoted. Diagnostics go to log files, never to a console: adding
`-windowsconsole` to the Wails build is forbidden (asserted in
`scripts/tests/desktop-name-contract-test.sh`).

Each Windows build also runs an automatic launch smoke test
(`ci-assemble.sh` passes `-LaunchSmoke`): `ALCHEMY_SMOKE=1` starts the real
`AlchemyFurnace.exe` with `AppData` redirected to a temporary directory,
asserts the process survives with a `python.exe` child, and asserts both
`MainWindowHandle`s are `0` — any non-zero handle (black console flash) fails
the package job. The smoke test is not a substitute for the manual table
above: CI has no visible desktop, so the four entries are still accepted by
hand on Windows 10 and 11.

## Automatic release

After merging to `master` and checking CI, create and push the intended unused semantic-version tag at the verified release commit. The workflow validates and packages that tag. For example:

```bash
git tag -a vX.Y.Z <verified-master-commit> -m "Release vX.Y.Z"
git push origin refs/tags/vX.Y.Z
```

The `Release desktop` workflow can also be dispatched manually for an existing
tag. It is callable from another workflow through `workflow_call`, with `tag`
as its input.

## Local package

Run on the target architecture so Python wheels and native Wails libraries
match the package:

```bash
make desktop-package PLATFORM=darwin-arm64 VERSION=dev
make desktop-package PLATFORM=darwin-amd64 VERSION=dev
make desktop-package PLATFORM=windows-amd64 VERSION=dev
```

Required tools are Go, Node.js, pnpm, and Wails. Windows additionally needs
NSIS; macOS uses the system `codesign`, `hdiutil`, and `ditto` tools.

## Signing

macOS bundles are ad-hoc signed after the Python runtime is assembled. This is
important: modifying `Contents/Resources` after signing invalidates the bundle.
Set `MACOS_SIGN_IDENTITY` only on a runner where that identity and its private
key are already installed. Apple notarization and Windows Authenticode signing
remain credential-dependent deployment steps.
