package main

import (
	"context"
	"fmt"
	"net"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"unicode/utf16"

	"time"
)

const createNoWindow = 0x08000000

// hiddenCmd returns a command that never flashes a console window.
func hiddenCmd(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
	return c
}

// hiddenCmdContext is hiddenCmd with a cancellable deadline.
func hiddenCmdContext(ctx context.Context, name string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
	return c
}

// wslArgs builds wsl.exe args; an empty distro means the default distro.
func wslArgs(cfg *Config, extra ...string) []string {
	var args []string
	if cfg.Distro != "" {
		args = append(args, "-d", cfg.Distro)
	}
	return append(args, extra...)
}

// decodeUTF16 decodes wsl.exe output (UTF-16LE, often with BOM).
func decodeUTF16(b []byte) string {
	if len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE {
		b = b[2:]
	}
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
	}
	return string(utf16.Decode(u))
}

// wslRunning reports whether the target distro appears in `wsl --list --running`.
// With an empty Distro config, any running distro counts. Localized
// "no running distributions" notices (and other non-name lines) must NOT count.
func wslRunning(ctx context.Context, cfg *Config) bool {
	c := hiddenCmd("wsl.exe", "--list", "--running", "--quiet")
	out, err := c.Output()
	if err != nil {
		return false
	}
	names := decodeUTF16(out)
	entries := distroLines(names)
	if cfg.Distro == "" {
		return len(entries) > 0
	}
	for _, line := range entries {
		if strings.EqualFold(line, cfg.Distro) {
			return true
		}
	}
	return false
}

// distroLines strips the noise from `wsl --list` output: \x00 padding, the
// default marker, and localized informational notices such as
// "Windows Subsystem for Linux has no running distributions."
func distroLines(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.ReplaceAll(line, "\x00", "")
		line = strings.TrimSpace(line)
		line = strings.TrimSpace(strings.TrimPrefix(line, "* "))
		line = strings.TrimSpace(strings.TrimSuffix(line, " (Default)"))
		line = strings.TrimSpace(strings.TrimSuffix(line, " (default)"))
		line = strings.TrimSpace(strings.TrimSuffix(line, " (默认)"))
		if line == "" {
			continue
		}
		low := strings.ToLower(line)
		if strings.Contains(low, "no running distribution") ||
			strings.Contains(line, "没有正在运行") || strings.Contains(line, "沒有正在執行") ||
			strings.Contains(low, "windows subsystem for linux") {
			continue
		}
		out = append(out, line)
	}
	return out
}

// hermesUp reports whether the Hermes port accepts a TCP connection.
// It first tries check_addr as configured; if that host is loopback and the
// dial fails, it retries the same port on the WSL VM's own IP (WSL NAT
// localhost forwarding can be stale right after a Windows boot).
func hermesUp(cfg *Config) bool {
	if dialTCP(cfg.CheckAddr) {
		return true
	}
	host, port, err := net.SplitHostPort(cfg.CheckAddr)
	if err != nil {
		return false
	}
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return false
	}
	ip := cachedWslIP(cfg)
	if ip == "" {
		return false
	}
	return dialTCP(net.JoinHostPort(ip, port))
}

func dialTCP(addr string) bool {
	conn, err := net.DialTimeout("tcp", addr, 1200*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

var wslIPCache struct {
	sync.Mutex
	ip string
	at time.Time
}

// cachedWslIP returns the WSL VM's IP (first address from `hostname -I`),
// cached for 60 seconds so polling stays cheap.
func cachedWslIP(cfg *Config) string {
	wslIPCache.Lock()
	if wslIPCache.ip != "" && time.Since(wslIPCache.at) < 60*time.Second {
		ip := wslIPCache.ip
		wslIPCache.Unlock()
		return ip
	}
	wslIPCache.Unlock()
	c := hiddenCmd("wsl.exe", wslArgs(cfg, "--exec", "sh", "-c", "hostname -I")...)
	out, err := c.Output()
	if err != nil {
		return ""
	}
	fields := strings.Fields(decodeUTF16(out))
	if len(fields) == 0 {
		return ""
	}
	wslIPCache.Lock()
	wslIPCache.ip = fields[0]
	wslIPCache.at = time.Now()
	wslIPCache.Unlock()
	return fields[0]
}

// keepalive manages the optional `sleep infinity` child that holds the WSL
// instance open in "process" mode.
type keepalive struct {
	mu  sync.Mutex
	cmd *exec.Cmd
}

func (k *keepalive) running() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.cmd != nil
}

func (k *keepalive) start(cfg *Config) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.cmd != nil {
		return nil
	}
	c := hiddenCmd("wsl.exe", wslArgs(cfg, "--exec", "/bin/sh", "-c", "sleep infinity")...)
	if err := c.Start(); err != nil {
		return err
	}
	k.cmd = c
	go func() {
		_ = c.Wait()
		k.mu.Lock()
		if k.cmd == c {
			k.cmd = nil
		}
		k.mu.Unlock()
	}()
	return nil
}

func (k *keepalive) stop() {
	k.mu.Lock()
	c := k.cmd
	k.cmd = nil
	k.mu.Unlock()
	if c != nil && c.Process != nil {
		_ = c.Process.Kill()
	}
}

var ka = &keepalive{}

// startWsl boots the distro according to the selected keepalive mode.
func startWsl(cfg *Config) error {
	if cfg.KeepaliveMode == "process" {
		return ka.start(cfg)
	}
	c := hiddenCmd("wsl.exe", wslArgs(cfg, "--exec", "true")...)
	return c.Run()
}

// stopWsl shuts WSL down entirely; the keepalive child exits with it.
func stopWsl(cfg *Config) {
	ka.stop()
	c := hiddenCmd("wsl.exe", "--shutdown")
	_ = c.Run()
}

// restartHermes restarts the systemd user services inside WSL.
func restartHermes(cfg *Config) error {
	script := "systemctl --user restart hermes-dashboard.service hermes-gateway.service"
	c := hiddenCmd("wsl.exe", wslArgs(cfg, "--exec", "sh", "-lc", script)...)
	var stderr strings.Builder
	c.Stderr = &stderr
	if err := c.Run(); err != nil {
		return err
	}
	return nil
}

// openBrowser opens a URL via the user's default browser.
func openBrowser(url string) {
	c := hiddenCmd("rundll32", "url.dll,FileProtocolHandler", url)
	_ = c.Start()
}

// webappLink runs `hermes webapp --no-open` inside WSL and returns the
// one-use sign-in link (valid ~60s) it prints.
func webappLink(cfg *Config) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	c := hiddenCmdContext(ctx, "wsl.exe", wslArgs(cfg, "--exec", "bash", "-lc", "hermes webapp --no-open")...)
	out, err := c.CombinedOutput()
	text := string(out)
	if err != nil {
		return "", fmt.Errorf("%v: %s", err, firstLine(text))
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "http://") || strings.HasPrefix(line, "https://") {
			return line, nil
		}
	}
	return "", fmt.Errorf("输出中没有链接: %s", firstLine(text))
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}
