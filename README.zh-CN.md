# hermes-wsl-tray

[English → README.md](README.md)

Hermes 专用 WSL 托盘小程序：状态显示 + 一键启停 + WebApp/面板快捷打开。绿色单文件（~3.8MB），免安装，Go + energye/systray 构建。

## 为什么需要它

WSL2 在最后一个终端窗口关闭后几秒就会回收发行版，Hermes 的 systemd 服务随之被杀。官方的变通办法是挂一个隐藏的 `sleep infinity` 任务；本工具把整套东西收进托盘图标：手动启停、状态一目了然，外加 Hermes-on-WSL 日常小工具（Webapp 一次性登录链接、服务重启）。

## 图标状态

| 图标 | 含义 |
|---|---|
| 🟢 绿 | WSL 运行中，Hermes 面板正常响应 |
| 🟡 橙 | WSL 运行中，但 Hermes 面板无响应 |
| ⚪ 灰 | WSL 已停止 |

## 菜单功能

- **启动 WSL**：按当前"保活方式"启动（全程无窗口）
- **停止 WSL**：`wsl --shutdown`，完全关闭 WSL
- **保活方式**（子菜单，二选一）：
  - *配置文件保活（推荐）*：依赖 `%UserProfile%\.wslconfig` 的 `[general] instanceIdleTimeout=-1`，
    启动只是拉起 WSL，无常驻进程（WSL ≥ 2.5.4 官方修复）
  - *保活进程（sleep infinity）*：托盘持有 `wsl --exec sh -c "sleep infinity"` 子进程，
    适合旧版 WSL 或不想改 .wslconfig 的情况
- **打开 WebApp**：在 WSL 里执行 `hermes webapp --no-open` 取一次性登录链接（60 秒内有效），再用 Windows 默认浏览器打开
- **打开 Hermes 面板**：用默认浏览器打开面板地址
- **重启 Hermes 服务**：在 WSL 内 `systemctl --user restart hermes-dashboard hermes-gateway`
- **开机自启**：写入 HKCU Run 键，登录 Windows 自动运行
- **退出**：只退出托盘，不影响 WSL 当前运行状态

## 快速开始

1. 从 [Releases](../../releases) 下载 `HermesWSLTray.exe`（或自行构建），放到任意文件夹。
2. （推荐，一次性）创建 `%UserProfile%\.wslconfig`：
   ```ini
   [general]
   instanceIdleTimeout=-1
   ```
   然后执行一次 `wsl --shutdown` 生效。之后关任何窗口 WSL 都不会再被回收。
3. 双击 exe，右键托盘图标启动 WSL、打开 WebApp。

## 配置（config.json，放在 exe 旁边，全部可选）

```json
{
  "distro": "",                  // WSL 发行版名；留空 = 默认发行版
  "panel_url": "http://localhost:9119",  // 面板地址（浏览器打开用）
  "check_addr": "127.0.0.1:9119",        // 状态检测的 TCP 地址
  "keepalive_mode": "config",    // "config" 或 "process"，菜单可切换并回写
  "autostart": false
}
```

改完 config.json 重启托盘生效（退出再打开）。

## 从源码构建

```bash
python3 tools/genicons.py          # 只有改图标时才需要
GOOS=windows GOARCH=amd64 go build -ldflags "-H=windowsgui -s -w" -o dist/HermesWSLTray.exe .
```

## 许可证

[MIT](LICENSE)
