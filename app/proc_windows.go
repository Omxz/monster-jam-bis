//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

const createNoWindow = 0x08000000

func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

// edgePath finds Microsoft Edge, which every Windows 10 and 11 has. Its --app mode gives the
// app a window of its own, without tabs or an address bar.
func edgePath() string {
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
		base := os.Getenv(env)
		if base == "" {
			continue
		}
		p := filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func openDefaultBrowser(url string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

const runKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

func setAutostart(on bool) error {
	if !on {
		err := exec.Command("reg", "delete", runKey, "/v", "MonsterJam", "/f").Run()
		if err != nil && !autostartEnabled() {
			return nil
		}
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command("reg", "add", runKey, "/v", "MonsterJam", "/t", "REG_SZ", "/d", `"`+exe+`" --background`, "/f")
	hideWindow(cmd)
	return cmd.Run()
}

func autostartEnabled() bool {
	cmd := exec.Command("reg", "query", runKey, "/v", "MonsterJam")
	hideWindow(cmd)
	return cmd.Run() == nil
}
