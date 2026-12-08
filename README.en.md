<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/banner-dark.svg">
    <img src="docs/images/banner-light.svg" alt="cursor-inner" width="100%">
  </picture>
</p>

<p align="center">
  Per-app proxy for Codex, Antigravity, Cursor, Grok &amp; Gemini (no system TUN) · Cursor &amp; Antigravity account switcher · Custom models in Cursor
</p>

<p align="center">
  <a href="https://github.com/CSGrandeur/cursor-inner/releases/latest"><img src="https://img.shields.io/github/v/release/CSGrandeur/cursor-inner?style=flat-square&color=ff5a2b&label=release" alt="Release"></a>
  <a href="https://github.com/CSGrandeur/cursor-inner/releases"><img src="https://img.shields.io/github/downloads/CSGrandeur/cursor-inner/total?style=flat-square&color=151514&label=downloads" alt="Downloads"></a>
  <a href="https://github.com/CSGrandeur/cursor-inner/stargazers"><img src="https://img.shields.io/github/stars/CSGrandeur/cursor-inner?style=flat-square&color=151514&label=stars" alt="Stars"></a>
  <a href="#installation"><img src="https://img.shields.io/badge/platform-Windows%20%7C%20macOS%20%7C%20Linux-151514?style=flat-square" alt="Platform"></a>
  <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.26-151514?style=flat-square&logo=go&logoColor=white" alt="Go"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/CSGrandeur/cursor-inner?style=flat-square&color=151514" alt="License"></a>
</p>

<p align="center">
  <a href="README.md">简体中文</a> · <b>English</b>
  <br>
  <a href="#what-it-does">What it does</a> · <a href="#screenshots">Screenshots</a> · <a href="#installation">Installation</a> · <a href="#usage">Usage</a> · <a href="#traffic-flow">Traffic flow</a> · <a href="#faq">FAQ</a>
</p>

---

A small local tool for three things that come up every day with AI desktop apps: routing specific clients through your proxy without turning on a system-wide TUN, switching between multiple Cursor and Antigravity accounts, and calling your own model APIs inside Cursor. Runs on Windows, macOS, and Linux, supports English and Chinese in the UI, and listens on `127.0.0.1` only.

> Third-party model APIs bill according to their own pricing. cursor-inner is an independent open-source project and is not affiliated with Cursor, Anthropic, Google, OpenAI, or xAI.

## What it does

### 1. Per-app proxy without a system TUN

Point it at one outbound proxy (`socks5` or `http`, with or without auth) to route **Codex**, **Antigravity**, **Cursor**, **Grok**, and **Gemini** individually—without editing system proxy settings or `hosts`.

- **Official-only by default**: only official endpoints (OpenAI, Google / Antigravity / Gemini, Cursor, x.ai) go through your proxy while LAN and regular browsing stay direct. You can switch to **Global**, or turn on official-only TUN / Strict mode when needed.
- **Covers WSL**: taking over Antigravity also routes its WSL language server and remote downloads through your proxy without touching system or WSL config files.

### 2. Cursor & Antigravity account switching

Keep multiple **Cursor** and **Antigravity** accounts in the **Accounts** tab. Whichever app you used most recently moves to the first subtab automatically.

- **Multiple import options**: sign in via browser, paste tokens or cookies, batch-import JSON, or import the account currently signed into the app. Export backups stay local.
- **Quotas & switching**: view `ULTRA`, `PRO+`, `PRO`, `PLUS`, and `FREE` tiers, remaining quota, and reset timers. Switching closes the running app, writes credentials, and reopens it under your active takeover settings.

### 3. Custom models in Cursor

Add OpenAI Chat, OpenAI Responses, or Anthropic-compatible endpoints. They are appended to the end of Cursor's model list while official models pass through untouched.

- **Provider groups**: share base URL, API type, and key across models from the same provider, switch between multiple plans (e.g., Pay-as-you-go / Token Plan) from the group header, or override settings per model.
- **Works with Agent tools**: discover upstream models and run capability/speed tests. Models with tool-calling support can read and edit files, run commands, invoke MCP tools, and spawn subagents, with safe resume and fallback models on rate limits or auth errors.

## Screenshots

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/window-accounts-en-dark.png">
    <img src="docs/images/window-accounts-en-light.png" alt="Accounts tab for Cursor and Antigravity" width="90%">
  </picture>
  <br>
  <sub>Accounts: view tiers and remaining quotas, and switch Cursor / Antigravity accounts in one click</sub>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/window-en-dark.png">
    <img src="docs/images/window-en-light.png" alt="Custom models and provider groups" width="90%">
  </picture>
  <br>
  <sub>Models: provider groups, plan selector, capability probe, and upstream model discovery</sub>
</p>

## Installation

**macOS / Linux**

```bash
curl -fsSL https://raw.githubusercontent.com/CSGrandeur/cursor-inner/main/install.sh | sh
```

**Windows (PowerShell)**

```powershell
irm https://raw.githubusercontent.com/CSGrandeur/cursor-inner/main/install.ps1 | iex
```

The installer picks the right binary for your OS and CPU, verifies `SHA256SUMS.txt`, and installs into your user directory without admin rights. Pin a version with `CURSOR_INNER_VERSION=v0.7.5`.

<details>
<summary>Install paths</summary>

| Platform | Location | How to run |
| --- | --- | --- |
| Windows | `%LOCALAPPDATA%\Programs\cursor-inner\` | `cursor-inner` from the Start menu |
| macOS | `~/.local/bin/cursor-inner` | Run `cursor-inner` in Terminal |
| Linux | `~/.local/bin/cursor-inner` | App menu or run `cursor-inner` in a terminal |

</details>

<details>
<summary>First-time Cursor takeover: trust the local CA</summary>

On first Cursor takeover, cursor-inner generates a local root certificate (`cursor-inner Local CA`) and asks your OS to trust it. Without this, Cursor cannot connect through the local proxy.

| Platform | Prompt |
| --- | --- |
| Windows | Certificate install dialog — choose Yes |
| macOS | Login password prompt to add and trust the certificate in your login keychain |
| Linux | polkit prompt (also installs `certutil` if missing) |

On headless systems, the settings page and terminal print a `sudo` command you can copy.

</details>

<details>
<summary>Manual download</summary>

Grab the archive for your platform from [Releases](https://github.com/CSGrandeur/cursor-inner/releases/latest):

| Platform | File |
| --- | --- |
| Windows 10 / 11 | `cursor-inner-<version>-windows-amd64.exe` |
| macOS (Apple silicon / Intel) | `cursor-inner-<version>-darwin-arm64.tar.gz` / `darwin-amd64.tar.gz` |
| Linux (x86_64 / ARM64) | `cursor-inner-<version>-linux-amd64.tar.gz` / `linux-arm64.tar.gz` |

Binaries are not code-signed. Using the install script normally avoids Gatekeeper/SmartScreen blocks. If you downloaded manually from a browser:
- **Windows**: run `Unblock-File .\cursor-inner-<version>-windows-amd64.exe` in PowerShell first.
- **macOS**: run `xattr -d com.apple.quarantine cursor-inner` first.

</details>

## Usage

1. Run `cursor-inner` to open the local settings page. The top bar lets you launch Cursor, Codex, Grok, Antigravity, or Gemini directly with active takeover settings.
2. **Proxy only**: enter your outbound proxy on **Network** and flip on the apps you want to route (Official only by default).
3. **Switch accounts**: open **Accounts** to add, import, or switch **Cursor** and **Antigravity** sessions.
4. **Custom models in Cursor**: add endpoints or create a group on **Models** (use **Discover models** if you don't know the exact model ID), run **Test**, then pick the model in Cursor. An open Cursor window refreshes its model list about every 5 minutes when focused; to see changes right away, click **Refresh model list** in Cursor Settings → Models or run **Reload Window**.
5. **Quit**: click **Quit** in the web UI (on Windows, closing the window hides to the system tray; quit from the tray menu). Cursor's original proxy settings are restored automatically, and you'll be asked before closing taken-over apps; on next launch you can **Restore** or **Dismiss** them from the top bar.

> [!IMPORTANT]
> Selecting **Auto** in Cursor only uses official models. Pick your custom model explicitly from the list to use it.

### Tabs at a glance

Append `#models`, `#accounts`, `#network`, `#general`, or `#update` to jump straight to a tab.

| Tab | What's in it |
| --- | --- |
| **Models** | Cursor only. Add models and provider groups, switch plans, test capabilities, and duplicate entries. Optionally override context window, max output, image caps, reasoning, Fast mode, cache key, and comma-separated fallback models. |
| **Accounts** | Manage Cursor (JWT / cookie / `user_xxx::eyJ...` / JSON) and Antigravity (`1//` refresh token / JSON) sessions. Browser login, import active session, in-place quota refresh, local backup export, and atomic host + WSL credential writes with automatic rollback. |
| **Network** | Outbound proxy (leave blank for direct; bare `host:port` auto-detects socks5 vs http), scope (**Global** / **Official only**), per-app takeover toggles for all five clients, TUN mode, and Strict mode. If started before your proxy software, it waits (`Waiting for proxy…`) and attaches automatically without leaking official traffic direct. |
| **General** | OpenAI-compatible image generation endpoint (`GenerateImage` in Agent), start at login, plus **Run in background** and **Notifications** on Windows. |
| **Update** | Check and install signed releases. Cursor and Grok keep running across hot handover; failed checks roll back automatically. |

<details>
<summary>Command-line flags</summary>

| Flag | Effect |
| --- | --- |
| `--no-takeover` | Open the settings page only; do not touch Cursor settings or close Cursor |
| `--debug` | Run a separate copy with a temporary data directory; leaves active Cursor and Grok untouched |
| `--verbose` | Print debug logs to the console |
| `--data-dir <dir>` | Use a custom data directory |

</details>

## Traffic flow

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/flow-en-dark.svg">
    <img src="docs/images/flow-en-light.svg" alt="cursor-inner traffic routing diagram" width="100%">
  </picture>
</p>

- **Cursor**: proxy-aware traffic hits `127.0.0.1` first. Custom models call your configured API directly from this machine; official requests go to Cursor as-is; unrelated hosts tunnel without decryption.
- **Codex / Antigravity (incl. WSL) / Grok / Gemini**: routed through per-process proxy settings and local loopback bridges to your outbound proxy without a system TUN. Under **Official only**, non-official hosts connect directly.
- **Gemini Desktop note**: recent Gemini Desktop builds reject `--proxy-server` on the command line, so takeover sets per-process proxy environment variables and disables QUIC while its web view uses the system proxy or official-only TUN.

## Known limitations

- Web search merges Bing, DuckDuckGo, and Baidu. If Baidu returns a captcha page, results from the other two remain.
- When a custom model is selected, typing `@` does not open Cursor's file picker; drag files into the chat or use **Add to Chat**.
- Endpoints that do not report cache-hit metrics won't show a cache hit rate in the UI.
- Signing in to or refreshing Antigravity accounts requires Antigravity to be installed locally first.
- HTTP proxies cannot intercept STUN/TURN on port 3478. Turn on official-only TUN when you need WebRTC features such as Antigravity Remote Control.

## FAQ

<details>
<summary>I selected Auto. Why isn't my custom model used?</summary>

Auto only picks among official models. Select your custom model directly from the model list.

</details>

<details>
<summary>Can I switch between a custom model and an official model in the same chat?</summary>

Yes. Switching from a custom model (even after tool calls) to an official model—or back again—continues the same conversation.

</details>

<details>
<summary>Can a custom model edit files and run commands?</summary>

Yes, if the model supports tool calls. In Agent it can read, search, edit, and delete files, edit notebooks, run commands, call MCP tools, and spawn subagents. File edits preview diffs before applying; commit messages, chat titles, and Tab completion stay on Cursor.

Active tool calls stay alive via execution heartbeats. If a stream drops early, the turn pauses and preserves dispatched calls for recovery instead of silently re-running side-effecting commands.

</details>

<details>
<summary>Where are API keys and account tokens stored?</summary>

| Platform | Data directory |
| --- | --- |
| Windows | `%APPDATA%\cursor-inner\` |
| macOS | `~/Library/Application Support/cursor-inner/` |
| Linux | `~/.config/cursor-inner/` (or `$XDG_CONFIG_HOME/cursor-inner/`) |

`config.json` stores switches, proxy settings, and custom models (**API keys are stored in plain text**). `cursor-accounts.json` and `antigravity-accounts.json` store saved account tokens. All files are user-readable only, and all local listeners bind to `127.0.0.1`.

</details>

<details>
<summary>If cursor-inner exits unexpectedly, does Cursor lose internet access?</summary>

No. On exit or termination, cursor-inner restores your previous proxy settings and closes any taken-over Cursor instance so reopening it works normally.

</details>

<details>
<summary>Will it keep working after Cursor updates?</summary>

Official models are unaffected, and custom models run locally. If a Cursor update changes protocol framing and breaks turns, update `cursor-inner` to the latest release and restart Cursor once.

</details>

<details>
<summary>How do I uninstall it?</summary>

1. Turn off start at login if enabled, then click **Quit**.
2. Remove the local root certificate:

   | Platform | Command |
   | --- | --- |
   | Windows | `certutil -user -delstore Root "cursor-inner Local CA"` |
   | macOS | `security delete-certificate -c "cursor-inner Local CA" ~/Library/Keychains/login.keychain-db` |
   | Linux (NSS) | `certutil -d sql:$HOME/.pki/nssdb -D -n "cursor-inner Local CA"` |
   | Debian / Ubuntu | `sudo rm /usr/local/share/ca-certificates/cursor-inner.crt && sudo update-ca-certificates --fresh` |
   | Fedora / RHEL | `sudo rm /etc/pki/ca-trust/source/anchors/cursor-inner.pem && sudo update-ca-trust` |
   | Arch and others | `sudo trust anchor --remove ~/.config/cursor-inner/ca/ca.crt` |

3. Delete the data directory and binary. If installed via script, also remove `cursor-inner.lnk` from the Start menu (Windows) or `~/.local/share/applications/cursor-inner.desktop` (Linux).

</details>

## Building from source

Requires Go 1.26+:

```bash
go test ./...
./build.sh windows
./build.sh darwin arm64
VERSION=v0.7.5 ./build.sh linux
```

## Acknowledgements

Cursor protocol handling is inspired by [cursor-byok](https://github.com/leookun/cursor-byok). Third-party dependency licenses are listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

---

<p align="center">
  <img src="assets/icon.svg" width="28" alt=""><br>
  <sub><a href="LICENSE">MIT</a> © 2026 CSGrandeur · <a href="CHANGELOG.md">Changelog</a> · <a href="SECURITY.md">Security</a></sub>
</p>
