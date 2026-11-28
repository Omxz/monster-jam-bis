package main

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// The app updates itself from the monster-jam-bis releases: it downloads the new .exe next to
// itself and swaps it in when it closes, or when you press Restart.

const appRepo = "Omxz/monster-jam-bis"

type UpdateStatus struct {
	Current string `json:"current"`
	Latest  string `json:"latest,omitempty"`
	Ready   bool   `json:"ready"` // downloaded; a restart applies it
	Error   string `json:"error,omitempty"`
}

type Updater struct {
	mu      sync.Mutex
	status  UpdateStatus
	exe     string
	restart bool
}

func NewUpdater(dataDir string) *Updater {
	exe, _ := os.Executable()
	return &Updater{status: UpdateStatus{Current: version}, exe: exe}
}

func (u *Updater) Status() UpdateStatus {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.status
}

// Cleanup removes the copy an earlier update moved aside.
func (u *Updater) Cleanup() {
	if u.exe != "" {
		_ = os.Remove(u.exe + ".old")
	}
}

// Check downloads a newer release. With apply, it is swapped in at once (the app isn't running a window).
func (u *Updater) Check(apply bool) {
	if version == "dev" || u.exe == "" {
		return
	}
	rel, err := latestRelease(appRepo)
	if err != nil {
		u.mu.Lock()
		u.status.Error = err.Error()
		u.mu.Unlock()
		return
	}
	u.mu.Lock()
	u.status.Latest = rel.Tag
	u.mu.Unlock()
	if rel.Tag == version {
		return
	}
	a := rel.asset(func(n string) bool { return strings.EqualFold(n, "MonsterJam.exe") })
	if a == nil {
		return
	}
	data, err := download(a.URL)
	if err != nil {
		u.mu.Lock()
		u.status.Error = err.Error()
		u.mu.Unlock()
		return
	}
	// Windows lets a running .exe be renamed but not overwritten.
	if err := os.WriteFile(u.exe+".new", data, 0o755); err != nil {
		return
	}
	if err := os.Rename(u.exe, u.exe+".old"); err != nil {
		log.Printf("update: %v", err)
		return
	}
	if err := os.Rename(u.exe+".new", u.exe); err != nil {
		_ = os.Rename(u.exe+".old", u.exe)
		log.Printf("update: %v", err)
		return
	}
	log.Printf("downloaded Monster Jam %s", rel.Tag)
	u.mu.Lock()
	u.status.Ready = true
	u.mu.Unlock()
	_ = apply
}

// RequestRestart makes the app start the new version once it has shut down.
func (u *Updater) RequestRestart() {
	u.mu.Lock()
	u.restart = u.status.Ready
	u.mu.Unlock()
}

func (u *Updater) RestartIfReady() {
	u.mu.Lock()
	restart := u.restart
	u.mu.Unlock()
	if restart {
		cmd := exec.Command(u.exe)
		cmd.Dir = filepath.Dir(u.exe)
		_ = cmd.Start()
	}
}
