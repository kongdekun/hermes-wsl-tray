package main

import (
	"context"
	_ "embed"
	"errors"
	"time"

	"github.com/energye/systray"
	"golang.org/x/sys/windows"
)

//go:embed icons/green.ico
var iconGreen []byte

//go:embed icons/amber.ico
var iconAmber []byte

//go:embed icons/gray.ico
var iconGray []byte

// version is injected at release build time via -ldflags "-X main.version=vX.Y.Z".
var version = "dev"

type state int

const (
	stateStopped state = iota
	stateNoHermes
	stateOK
)

var (
	cfg      *Config
	mStatus  *systray.MenuItem
	refresh  = make(chan struct{}, 1)
)

func main() {
	// single instance: a second launch exits silently
	name, _ := windows.UTF16PtrFromString("HermesWSLTraySingleInstance")
	if _, err := windows.CreateMutex(nil, true, name); errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return
	}
	systray.Run(onReady, onExit)
}

func onReady() {
	cfg = loadConfig()

	systray.SetIcon(iconGray)
	systray.SetTooltip("Hermes WSL 托盘 " + version)

	mStatus = systray.AddMenuItem("状态：正在检测…", "")
	mStatus.Disable()
	systray.AddSeparator()

	mStart := systray.AddMenuItem("启动 WSL", "按所选保活方式启动 WSL")
	mStop := systray.AddMenuItem("停止 WSL", "wsl --shutdown，完全关闭")
	systray.AddSeparator()

	mMode := systray.AddMenuItem("保活方式", "启动 WSL 时采用的保活策略")
	mModeConfig := mMode.AddSubMenuItem("配置文件保活（推荐）", "依赖 .wslconfig 的 instanceIdleTimeout=-1，无常驻进程")
	mModeProcess := mMode.AddSubMenuItem("保活进程（sleep infinity）", "托盘持有保活子进程，不修改 .wslconfig")
	updateModeChecks(mModeConfig, mModeProcess)

	mOpen := systray.AddMenuItem("打开 Hermes 面板", cfg.PanelURL)
	mWebapp := systray.AddMenuItem("打开 WebApp", "获取一次性登录链接并在浏览器打开 Hermes Webapp（60 秒内有效）")
	mRestart := systray.AddMenuItem("重启 Hermes 服务", "systemctl --user restart hermes-dashboard hermes-gateway")
	systray.AddSeparator()

	mAutostart := systray.AddMenuItem("开机自启", "登录 Windows 后自动运行本托盘")
	if autostartEnabled() {
		mAutostart.Check()
	}
	mDiag := systray.AddMenuItem("诊断（生成 diag.txt）", "收集现场信息并用记事本打开，排查状态显示问题")
	mQuit := systray.AddMenuItem("退出", "退出托盘（不影响 WSL 运行状态）")

	mStart.Click(func() {
		go func() {
			mStatus.SetTitle("状态：正在启动 WSL…")
			if err := startWsl(cfg); err != nil {
				mStatus.SetTitle("状态：启动失败 — " + err.Error())
			}
			time.Sleep(2 * time.Second)
			kick()
		}()
	})
	mStop.Click(func() {
		go func() {
			mStatus.SetTitle("状态：正在停止 WSL…")
			stopWsl(cfg)
			time.Sleep(2 * time.Second)
			kick()
		}()
	})
	mOpen.Click(func() { openBrowser(cfg.PanelURL) })
	mWebapp.Click(func() {
		go func() {
			mStatus.SetTitle("状态：正在获取 WebApp 登录链接…")
			link, err := webappLink(cfg)
			if err != nil {
				mStatus.SetTitle("状态：WebApp 打开失败 — " + err.Error())
				return
			}
			openBrowser(link)
			mStatus.SetTitle("状态：WebApp 已在浏览器打开（链接一次性有效）")
			time.Sleep(5 * time.Second)
			kick()
		}()
	})
	mRestart.Click(func() {
		go func() {
			mStatus.SetTitle("状态：正在重启 Hermes 服务…")
			if err := restartHermes(cfg); err != nil {
				mStatus.SetTitle("状态：重启失败 — " + err.Error())
				return
			}
			time.Sleep(2 * time.Second)
			kick()
		}()
	})
	mModeConfig.Click(func() {
		cfg.KeepaliveMode = "config"
		saveConfig(cfg)
		updateModeChecks(mModeConfig, mModeProcess)
		kick()
	})
	mModeProcess.Click(func() {
		cfg.KeepaliveMode = "process"
		saveConfig(cfg)
		updateModeChecks(mModeConfig, mModeProcess)
		kick()
	})
	mAutostart.Click(func() {
		on := !mAutostart.Checked()
		if err := setAutostart(on); err == nil {
			if on {
				mAutostart.Check()
			} else {
				mAutostart.Uncheck()
			}
		}
	})
	mDiag.Click(func() {
		go func() {
			mStatus.SetTitle("状态：正在收集诊断信息…")
			if path, err := runDiag(cfg); err != nil {
				mStatus.SetTitle("状态：诊断失败 — " + err.Error())
			} else {
				mStatus.SetTitle("状态：诊断已写入 " + path)
			}
		}()
	})
	mQuit.Click(func() { systray.Quit() })

	go pollLoop()
}

func onExit() {}

func pollLoop() {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	last := state(-1)
	for {
		probeOnce(&last)
		select {
		case <-tick.C:
		case <-refresh:
		}
	}
}

func probeOnce(last *state) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	wsl := wslRunning(ctx, cfg)
	st := stateStopped
	text := "状态：WSL 已停止"
	if wsl {
		if hermesUp(cfg) {
			st = stateOK
			text = "状态：WSL 运行中 · Hermes 正常"
		} else {
			st = stateNoHermes
			text = "状态：WSL 运行中 · Hermes 无响应"
		}
	}
	if *last != st {
		switch st {
		case stateOK:
			systray.SetIcon(iconGreen)
		case stateNoHermes:
			systray.SetIcon(iconAmber)
		default:
			systray.SetIcon(iconGray)
		}
		*last = st
	}
	mStatus.SetTitle(text)
}

func updateModeChecks(mModeConfig, mModeProcess *systray.MenuItem) {
	if cfg.KeepaliveMode == "process" {
		mModeProcess.Check()
		mModeConfig.Uncheck()
	} else {
		mModeConfig.Check()
		mModeProcess.Uncheck()
	}
}

func kick() {
	select {
	case refresh <- struct{}{}:
	default:
	}
}
