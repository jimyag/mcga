# MCGA - My Clipboard Guard Assistant

Clipboard parser for macOS, Windows, and Linux. MCGA watches the clipboard, runs built-in and custom parsers, then shows parsed results in a popover and an auto popup.

## Features

- macOS 15+ menu bar app, no Dock icon.
- Windows notification area app with auto popup, settings, single-instance replacement, and optional start at login.
- Clipboard auto-detection with hover-preserved popup.
- Current result and history in the menu bar popover.
- Clipboard history is ordered by activity: new clipboard entries, copied history items, and pasted history items move to the top.
- Copy parsed result content without copying parser titles.
- Parser settings window with Chinese / English UI, system / light / dark theme, history retention, overlay duration, a configurable history shortcut, parser search, and per-parser enable / overlay toggles.
- History and overlay on macOS and Windows:
  - Copying the same text again moves its history entry up instead of adding a duplicate.
  - The history window filters by type (text, image or file), time (today, last 7 or 30 days) and parser category. macOS uses `Tab` / `⇧Tab`, `⌘T` / `⌘⇧T` and `⌘P` / `⌘⇧P`; Windows uses `Tab` / `Shift+Tab`, `Ctrl+T` / `Ctrl+Shift+T` and `Ctrl+P` / `Ctrl+Shift+P`. Pins stay first, `⌘⌫` or `Ctrl+Backspace` deletes one item, and `⌘1`–`⌘9` or `Ctrl+1`–`Ctrl+9` pastes one of the first nine shown. While an input method is composing, keys go to the input method instead. Clearing history asks first, keeps pinned items, and ignores the filters and search.
  - Copied images are kept at full size, so copying them back from history loses nothing.
  - Parser settings and interface labels follow the selected language.
  - The popup can be turned off, its duration set, and each parser set to keep its results in history only.
  - Popups stack downward near the top-right notification area with the newest on top. Each shows every matching result directly; long output scrolls within half the screen height. Header controls stay visible while scrolling, and the close button dismisses only that popup.
  - Selecting text in the popup copies it. Copying or pasting a result, from the popup or from history, takes the whole result: all of a custom command's output, or formatted data without its summary line.
  - New text copied from the popup, by selecting it or with the copy button, is parsed again, joins history, and opens a popup when it matches. Copies from history do not trigger parsing.
  - Custom command parsers and the network parsers (IP, DNS) run after the others, and their results join the popup and history as they arrive.
  - Data size conversion distinguishes bits (`b`, `bit`) from bytes (`B`), decimal units (`kB`, `MB`, …) from binary units (`KiB`, `MiB`, …). It also accepts capacity suffixes such as `128Mi` and `1G`. Unitless nonnegative numbers are interpreted as bytes, with that assumption shown in the result. Output uses up to 12 significant digits; for example, `1048576` gives `1 MiB` and `1.048576 MB`, while `8 Mb` gives `1 MB`. Units are case-sensitive.
  - Bandwidth and transfer rate conversion accepts `Mbps`, `Gbps`, `MB/s`, `MiB/s`, and other bit/byte rates. For example, `100 Mbps` gives `12.5 MB/s`; plain numbers are not guessed to be rates. Size and rate results use ordinary decimals rather than scientific notation.
  - Copy a video link or share text from X/Twitter, Bilibili, Douyin, TikTok, YouTube, or Vimeo, or a direct video URL. The popup and history first resolve video metadata with yt-dlp; only confirmed videos show a download button, with a title, thumbnail, duration, and inline preview. Image-only posts and failed resolutions show no download button. Preview streams the video without starting a download or saving it to `~/Downloads`. Videos use the highest available quality and save to `~/Downloads`. Preparing, downloading, and merging progress appear in a persistent top-right popup with speed and remaining time. Clipboard popups stack below the download popup. One task runs at a time, with cancel, retry, open-file, file-manager reveal, and a close button after completion. Images are not downloaded.
  - Video downloads require local `yt-dlp` and `ffmpeg`. Missing yt-dlp prevents video resolution; missing ffmpeg disables the download button. Both cases name the missing tool, and MCGA does not install tools automatically. MCGA searches its platform tool folders and PATH, passes the URL as a process argument, and ignores yt-dlp configuration files. For a login-related failure, you can explicitly choose browser cookies to resolve or retry; a successful resolution retains that choice for downloading the same link. Copies alone do not start downloads or read browser cookies. Platform availability depends on yt-dlp support and the account's access.
  - JWT, PEM certificates and certificate chains, OpenSSH public keys, and MAC addresses are parsed locally. JWT results show decoded claims and UTC dates with an unverified-signature label; PEM results show subject, issuer, validity, SANs, key size, and a SHA-256 fingerprint without verifying the trust chain. SSH results show type, size, fingerprint, and comment. MAC results show normalized addresses and multicast/local administration bits.
- Built-in parsers for JWT, PEM certificates, SSH public keys, MAC addresses, data size and rate, UUID, ObjectID, hash, CIDR, IPv4/IPv6, timestamp, HTTP status, number base, Cron, URL, JSON, JSON5, XML, TOML, YAML, HTML entity, Unicode escape, Base64, DNS, video links, and keyword generators.
- Custom command parsers from local scripts.
- Automatic updates on macOS through Sparkle and on Windows through GitHub Releases.

## One app for every platform (preview)

The repository root holds a rewrite of MCGA in Go on [MyGo](https://github.com/egoist/mygo): one code base with native UI for macOS, Windows, and Linux. It replaces the Swift app in `macos/` and the WPF app in `windows/` once it has been checked on both systems; until then those are what releases ship, and Linux has only the new app.

![MCGA history on Linux](docs/images/go-history.png)

It reads the same `~/.config/mcga/custom_parsers.json`, and keeps the history files of the apps it replaces. Differences:

- Linux needs GTK 4.14+ and gtk4-layer-shell. On Wayland the compositor must offer the `ext-data-control` or `wlr-data-control` protocol, as KDE Plasma does. GNOME does not, so MCGA says there that it misses new copies.
- Linux enables the history shortcut by default (`Super+Shift+V`, called `Meta+Shift+V` on KDE). Saved shortcuts and explicit opt-outs are preserved. On macOS, enable `Cmd+Shift+V` in Settings. Wayland may ask you to confirm or change the keys. MCGA ignores copies marked secret by a password manager.
- On KDE Wayland, authorize keyboard input under Settings → Shortcut. If the portal grants persistent access, MCGA stores a single-use restore token in `~/.config/mcga/keyboard.restore` and replaces it at each successful restore. Disable automatic paste to forget it. After the portal restarts, MCGA rebinds the history shortcut and requests keyboard access again only with a saved token. KDE may ask for confirmation.
- Select an item with `Enter` or `Ctrl+1` through `Ctrl+9` to close history and send `Ctrl+V` to the window that receives focus. Avoid switching windows during paste. Without authorization, paste manually.
- Click an image to open it in a separate window. Zoom with the wheel or a pinch, drag to pan and double-click to fit. HEIC previews require ImageMagick 7 with HEIC support. MCGA keeps the original and pastes a full-resolution PNG.
- Choose Preview video in history or the popup to play a stream resolved by `yt-dlp`. Linux playback requires GStreamer with the base, good, bad and libav plugins. The Nix package includes these and ImageMagick. HLS streams that require custom HTTP headers may fail.
- Checking for updates opens the release page. Installation is manual.
- The GitHub parser uses GitHub CLI (`gh auth login`) to show repository descriptions and PR or issue titles. It sends the owner, repository and number to github.com, omitting query parameters, fragments and trailing PR or issue paths. Repeated links in a single copy share a lookup. Copying another standalone URL for the same item updates its history entry with the latest URL and preserves pinning. Titles, including those of private items, appear in history and popups. Disable GitHub in Settings to stop lookups.

Install on NixOS or with Nix, or build with Go 1.27.3+:

```bash
nix profile install github:jimyag/mcga
go build -tags mygo_nowebview -o mcga .
```

`go tool mygo build` makes the packages of each system (see `mygo.json`). MCGA then lives in the tray: click the icon, or start `mcga` again, to open the history.

## Screenshots

### macOS history

![MCGA macOS history with an image preview](docs/images/popover.png)

### macOS popup

![MCGA macOS popup showing multiple results and the close button](docs/images/overlay.png)

### macOS settings

![MCGA macOS settings](docs/images/settings.png)

### Windows

![MCGA Windows popup](docs/images/windows-popup.png)

![MCGA Windows notification area](docs/images/windows-notification-area.png)

## Installation

Download the latest DMG from the [Releases](https://github.com/jimyag/mcga/releases) page. Open the DMG and drag `MCGA.app` to your `Applications` folder.

**Note:** Because MCGA is an open-source tool and not signed with an Apple Developer certificate, macOS Gatekeeper may show a warning that the app "is damaged and can't be opened." You must manually remove the quarantine attribute before running it for the first time.

Open `Terminal` and run:

```bash
sudo xattr -rd com.apple.quarantine /Applications/MCGA.app
```

Enter your password when prompted. You can then open MCGA normally from Launchpad or your Applications folder.

Releases after v0.1.1 are signed with a stable self-signed certificate, so the Accessibility permission carries over when you upgrade. Upgrading from v0.1.1 or earlier needs one reset, see [Code signing](#code-signing).

From v0.1.5 on, MCGA updates itself: it checks the latest release once a day, and `Check for Updates…` in the menu bar item's right-click menu or in Settings checks right away. Versions before v0.1.5 need one manual install of a newer release first.

## Build

### macOS

Requirements:

- macOS 15+
- Swift 6 / Xcode Command Line Tools

First, enter the macOS directory:

```bash
cd macos
```

Verify core parsers:

```bash
swift run MCGASmokeTests
```

Build the executable:

```bash
swift build --product MCGA
```

Package `.build/MCGA.app`:

```bash
bash scripts/build-macos-app.sh
```

The app version comes from the latest git tag, for example `v0.1.3` becomes `0.1.3`, so a release only needs a new tag.

Package the release-style `.build/MCGA.dmg` used by GitHub Releases:

```bash
brew install create-dmg
bash scripts/package-macos-dmg.sh
```

Open the app:

```bash
open .build/MCGA.app
```

If an old version is running:

```bash
pkill MCGA
open .build/MCGA.app
```

After launch, click the `MCGA` menu bar item to view current results and history. Copy a supported value such as JSON, UUID, IP, timestamp, CIDR, HTTP status code, URL, HTML entities, Unicode escapes, XML, TOML, Base64, Cron, YAML, or a domain to trigger parsing.

#### Code signing

macOS ties the Accessibility permission to the app's signing identity. An ad-hoc signature is a new identity on every build, so every install has to be granted again. Local builds and releases therefore share one self-signed certificate:

- `scripts/build-macos-app.sh` and `scripts/package-macos-dmg.sh` sign with the `MCGA Self Signed` code signing certificate when it is in the keychain, and fall back to ad-hoc signing with a warning otherwise. `CODESIGN_IDENTITY` overrides the identity.
- The release workflow imports the same certificate from the `MACOS_SIGNING_CERT_P12` (base64-encoded `.p12`) and `MACOS_SIGNING_CERT_PASSWORD` repository secrets, and fails when they are missing.

Replacing the certificate changes the identity again, so keep the `.p12` backed up instead of creating a new one.

If direct paste stops working after the signing identity changes, for example the first install after switching from ad-hoc signing, reset and reopen the Accessibility permission:

```bash
pkill MCGA || true
tccutil reset Accessibility com.jimyag.mcga
open /Applications/MCGA.app
open "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility"
```

Enable `MCGA.app` again in System Settings > Privacy & Security > Accessibility.

#### Auto-update

The app embeds [Sparkle](https://sparkle-project.org). It reads `appcast.xml` from the latest GitHub release, and the release workflow signs `MCGA.zip` with Sparkle's EdDSA key and writes that appcast for every tag. Two pieces must match before a release:

- `SUPublicEDKey` in `Packaging/Info.plist`: the public key that `generate_keys` (in `.build/artifacts/sparkle/Sparkle/bin` after `swift package resolve`) prints when it creates the key in the login keychain.
- The `SPARKLE_PRIVATE_KEY` repository secret: the private key exported with `generate_keys -x`.

The release workflow fails when either is missing. Installed apps only accept updates signed by that key, so keep the exported private key backed up; replacing it means every user reinstalls manually once.

### Windows

Requirements:

- Windows 10/11
- .NET 8 SDK

Check clipboard read failure recovery in an isolated Windows session (this replaces its clipboard):

```powershell
dotnet run --project windows-smoke-tests\MCGASmokeTests.csproj
```

Build and publish a self-contained single-file executable:

```powershell
dotnet publish windows\MCGA.csproj -c Release -r win-x64 --self-contained true
```

The published executable is generated at:

```text
windows\bin\Release\net8.0-windows\win-x64\publish\MCGA.exe
```

MCGA runs in the Windows notification area. If the icon is hidden under `^`, pin it from Windows taskbar settings or drag it next to the other system tray icons. Start-at-login writes the current executable path to the current user's `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` registry key.

Windows behavior:

- Clipboard read failures are logged and the affected clipboard change is skipped; monitoring continues on the next change.
- Closing MCGA panels hides the window; it does not quit the app.
- To quit MCGA, use `Quit` from the notification area icon menu.
- Starting a new MCGA process replaces the old running process.
- Enabling start at login registers the exact executable path currently running.
- Left-clicking the notification icon opens the macOS-style two-pane history window; the right-click menu also exposes History and Settings.
- Text, copied images, and copied files are stored in history. Images keep an original file and a preview, files get image or text previews where possible, and pinned entries survive clearing and retention.
- Overlay behavior, history retention, the global history shortcut, and per-parser history-only mode are configured in Settings.
- Windows checks the latest GitHub Release once a day by default. A manual check is available in Settings and the notification-area menu.
- Windows installs an update only when the release includes both `MCGA.exe` and `MCGA.exe.sha256`. MCGA verifies the SHA-256, replaces the executable, restarts, and removes the previous binary. Missing checksums, network failures, or an unwritable install directory leave the running version unchanged and report the error.

## Custom Command Parsers

Custom parsers are loaded from:

```text
~/.config/mcga/custom_parsers.json
```

Only command parsers are supported. MCGA executes the configured command, writes the clipboard text to stdin, and reads stdout:

- exit code `0` means success
- empty stdout means no result
- the first stdout line is shown as the parsed value
- multi-line stdout is preserved as result details; on macOS the popup shows all of it, and copying or pasting the result takes all of it
- stderr is ignored
- command paths support absolute paths, `~`, `$HOME`, and `${HOME}`
- commands must be executable files
- `timeoutMs` is clamped to 50-10000 ms on macOS and 50-3000 ms on Windows, default 500 ms
- on macOS, edits to the config apply on the next copy or when Settings opens, and problems such as invalid JSON, an invalid `match` pattern, or a command that is missing or not executable are listed in Settings > Parsers

Example:

```json
{
  "parsers": [
    {
      "name": "Demo Command",
      "kind": "command",
      "description": {
        "zh": "执行本地命令解析 demo: 开头的剪切板内容。",
        "en": "Runs a local command for clipboard text starting with demo:."
      },
      "examples": [
        {
          "input": "demo:123",
          "expected": {
            "zh": "命令 stdout 的第一行会显示为解析结果。",
            "en": "The first stdout line is shown as the parsed result."
          }
        }
      ],
      "match": "^demo:",
      "command": "$HOME/.config/mcga/parsers/demo.sh",
      "args": [],
      "timeoutMs": 500,
      "enabled": true
    }
  ]
}
```

Example script:

```bash
#!/usr/bin/env bash
set -euo pipefail
input="$(cat)"
printf 'Parsed %s\n' "$input"
printf 'Original clipboard: %s\n' "$input"
```

## License

MIT
