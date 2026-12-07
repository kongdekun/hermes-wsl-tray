package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// runDiag collects the boot-time evidence needed to tell "WSL not running",
// "wrong distro running", "Hermes not up" and "localhost forwarding dead"
// apart, writes it to diag.txt next to the exe and opens it in Notepad.
func runDiag(cfg *Config) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "HermesWSLTray 诊断（%s） — %s\n", version, time.Now().Format("2006-01-02 15:04:05"))
	fmt.Fprintf(&b, "config: distro=%q panel_url=%q check_addr=%q keepalive_mode=%q\n\n",
		cfg.Distro, cfg.PanelURL, cfg.CheckAddr, cfg.KeepaliveMode)

	b.WriteString("== wsl --list --verbose （全部发行版与状态） ==\n")
	b.WriteString(rawWsl(cfg, "--list", "--verbose"))
	b.WriteString("\n== wsl --list --running --quiet （托盘探测用的原始输出） ==\n")
	b.WriteString(quoteRaw(rawWsl(cfg, "--list", "--running", "--quiet")))
	b.WriteString("\n== TCP 探测 ==\n")
	fmt.Fprintf(&b, "dial(%s) = %v\n", cfg.CheckAddr, dialTCP(cfg.CheckAddr))
	if ip := cachedWslIP(cfg); ip != "" {
		_, port, _ := splitHostPortSafe(cfg.CheckAddr)
		fmt.Fprintf(&b, "wsl IP = %s ; dial(%s) = %v\n", ip, netJoin(ip, port), dialTCP(netJoin(ip, port)))
	} else {
		b.WriteString("wsl IP = (取不到，WSL 可能没在运行)\n")
	}

	b.WriteString("\n== Windows 计划任务（含 wsl/keepalive/hermes 的行） ==\n")
	b.WriteString(filteredOut("schtasks.exe", "/query", "/fo", "csv", "/nh"))

	if wslRunning(nil, cfg) {
		b.WriteString("\n== WSL 内服务状态 ==\n")
		script := "systemctl --user is-active hermes-dashboard hermes-gateway; " +
			"systemctl --user is-enabled hermes-dashboard hermes-gateway; " +
			"loginctl show-user $(whoami) -p Linger"
		b.WriteString(rawWsl(cfg, "--exec", "sh", "-lc", script))
	}

	path := filepath.Join(exeDir(), "diag.txt")
	if err := os.WriteFile(path, []byte(b.String()), 0644); err != nil {
		return "", err
	}
	notepad := hiddenCmd("notepad.exe", path)
	_ = notepad.Start()
	return path, nil
}

// rawWsl runs wsl.exe and returns decoded output (or a note on failure).
func rawWsl(cfg *Config, args ...string) string {
	c := hiddenCmd("wsl.exe", wslArgs(cfg, args...)...)
	out, err := c.CombinedOutput()
	s := decodeUTF16(out)
	if err != nil {
		return fmt.Sprintf("(exit: %v)\n%s", err, s)
	}
	if strings.TrimSpace(s) == "" {
		return "(空输出)\n"
	}
	return s
}

// filteredOut runs a Windows command and keeps only lines matching wsl|keepalive|hermes.
func filteredOut(name string, args ...string) string {
	c := hiddenCmd(name, args...)
	out, _ := c.CombinedOutput()
	s := decodeUTF16(out)
	var kept []string
	for _, line := range strings.Split(s, "\n") {
		low := strings.ToLower(line)
		if strings.Contains(low, "wsl") || strings.Contains(low, "keepalive") || strings.Contains(low, "hermes") {
			kept = append(kept, strings.TrimSpace(line))
		}
	}
	if len(kept) == 0 {
		return "(无匹配任务)\n"
	}
	return strings.Join(kept, "\n") + "\n"
}

func quoteRaw(s string) string {
	if strings.TrimSpace(s) == "" {
		return "(空输出 — 若此时确实有发行版在跑，说明 wsl.exe 管道输出有坑)\n"
	}
	return fmt.Sprintf("%q\n", s)
}

func splitHostPortSafe(addr string) (string, string, error) {
	i := strings.LastIndex(addr, ":")
	if i < 0 {
		return "", "", fmt.Errorf("bad addr %q", addr)
	}
	return addr[:i], addr[i+1:], nil
}

func netJoin(host, port string) string {
	return host + ":" + port
}
