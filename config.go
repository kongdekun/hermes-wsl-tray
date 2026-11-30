package main

import (
	"encoding/json"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

// Config lives next to the exe as config.json; missing fields fall back to defaults.
type Config struct {
	Distro        string `json:"distro"`         // "" = default distro
	PanelURL      string `json:"panel_url"`      // opened in the browser
	CheckAddr     string `json:"check_addr"`     // TCP addr probed for Hermes dashboard
	KeepaliveMode string `json:"keepalive_mode"` // "config" (instanceIdleTimeout) or "process" (sleep infinity)
	Autostart     bool   `json:"autostart"`
}

const runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`
const runValueName = "HermesWSLTray"

func exeDir() string {
	p, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(p)
}

func configPath() string {
	return filepath.Join(exeDir(), "config.json")
}

func loadConfig() *Config {
	cfg := &Config{
		Distro:        "",
		PanelURL:      "http://localhost:9119",
		CheckAddr:     "127.0.0.1:9119",
		KeepaliveMode: "config",
	}
	b, err := os.ReadFile(configPath())
	if err == nil {
		_ = json.Unmarshal(b, cfg)
	}
	if cfg.KeepaliveMode != "config" && cfg.KeepaliveMode != "process" {
		cfg.KeepaliveMode = "config"
	}
	return cfg
}

func saveConfig(cfg *Config) {
	b, _ := json.MarshalIndent(cfg, "", "  ")
	_ = os.WriteFile(configPath(), b, 0644)
}

// autostartEnabled reports whether the Run key points at this exe.
func autostartEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue(runValueName)
	return err == nil && v != ""
}

// setAutostart writes or removes the HKCU Run entry for this exe.
func setAutostart(on bool) error {
	if !on {
		k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer k.Close()
		return k.DeleteValue(runValueName)
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return k.SetStringValue(runValueName, `"`+exe+`"`)
}
