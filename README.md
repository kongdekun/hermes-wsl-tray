# hermes-wsl-tray

A tiny Windows tray app for running [Hermes Agent](https://hermes-agent.nousresearch.com) on WSL2 — keep the WSL instance alive, see its status at a glance, and open the Hermes Webapp with one click.

Single static `.exe` (~3.8 MB), no runtime, no install. Built with Go + [energye/systray](https://github.com/energye/systray).

[中文说明 → README.zh-CN.md](README.zh-CN.md)

## Why

WSL2 shuts a distro down seconds after the last terminal closes, taking Hermes's systemd services with it. The official workaround is a hidden `sleep infinity` task; this app wraps the whole thing in a tray icon with manual start/stop control, plus the small conveniences of daily Hermes-on-WSL life (the Webapp's one-use sign-in link, service restarts).

## Features

- **Status icon** — 🟢 WSL + Hermes up / 🟡 WSL up, Hermes not responding / ⚪ WSL stopped (polled every 5 s)
- **Start / Stop WSL** — silent, no console windows (`wsl --shutdown` for stop)
- **Two keep-alive modes** (switchable from the menu):
  - *Config mode (recommended)* — relies on `instanceIdleTimeout=-1` in `%UserProfile%\.wslconfig`, zero resident processes (WSL ≥ 2.5.4)
  - *Process mode* — the tray holds a `wsl --exec sh -c "sleep infinity"` child; works on older WSL, no config change
- **Open Hermes Webapp** — runs `hermes webapp --no-open` in WSL, parses the one-use sign-in link (valid ~60 s) and opens it in your browser
- **Open Hermes Panel** — one click to the dashboard
- **Restart Hermes services** — `systemctl --user restart hermes-dashboard hermes-gateway`
- **Start with Windows** — HKCU `Run` key toggle
- Single-instance guard; all child processes hidden

## Quick start

1. Download `HermesWSLTray.exe` from [Releases](../../releases) (or build from source) into any folder.
2. (Recommended, one time) create `%UserProfile%\.wslconfig` with:
   ```ini
   [general]
   instanceIdleTimeout=-1
   ```
   then run `wsl --shutdown` once so it takes effect. This makes WSL survive terminal/window closes — no keep-alive process needed.
3. Double-click the exe. Right-click the tray icon to start WSL and open the Webapp.

## Configuration

`config.json` next to the exe (all fields optional):

```json
{
  "distro": "",
  "panel_url": "http://localhost:9119",
  "check_addr": "127.0.0.1:9119",
  "keepalive_mode": "config",
  "autostart": false
}
```

- `distro` — WSL distro name; empty = the default distro
- `panel_url` — dashboard URL opened from the menu
- `check_addr` — TCP address polled for the Hermes status dot (dashboard by default)
- `keepalive_mode` — `"config"` or `"process"`; the menu writes back to this file

## Build from source

Requires Go ≥ 1.21 and Python + Pillow (icons only, already committed).

```bash
python3 tools/genicons.py          # only if you change icons
GOOS=windows GOARCH=amd64 go build -ldflags "-H=windowsgui -s -w" -o dist/HermesWSLTray.exe .
```

## Releases

Pushing a `v*` tag triggers [.github/workflows/release.yml](.github/workflows/release.yml): it builds the exe (with the tag injected as the tray's version), zips it with the docs and publishes a GitHub Release. Pushes and PRs to `main` run a build check via [ci.yml](.github/workflows/ci.yml).

```bash
git tag v1.2.0 && git push origin v1.2.0
```

## License

[MIT](LICENSE)
