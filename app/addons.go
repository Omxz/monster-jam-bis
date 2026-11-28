package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// The addons the app looks after: MonsterJamBiS (bundled in the app) and WoWSims Exporter,
// which saves each character's gear and talents for the sim.

const wseRepo = "wowsims/exporter"

type AddonStatus struct {
	Name      string `json:"name"`
	Installed bool   `json:"installed"`
	Version   string `json:"version,omitempty"`
}

func tocVersion(dir, name string) (bool, string) {
	data, err := os.ReadFile(filepath.Join(dir, name+".toc"))
	if err != nil {
		return false, ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "## Version:"); ok {
			return true, strings.TrimSpace(v)
		}
	}
	return true, ""
}

func addonsDir(flavorPath string) string {
	return filepath.Join(flavorPath, "Interface", "AddOns")
}

func AddonStatuses(flavorPath string) []AddonStatus {
	var out []AddonStatus
	for _, name := range []string{addonName, wseAddon} {
		ok, v := tocVersion(filepath.Join(addonsDir(flavorPath), name), name)
		out = append(out, AddonStatus{Name: name, Installed: ok, Version: v})
	}
	return out
}

func bundledVersion(bundle fs.FS) string {
	data, err := fs.ReadFile(bundle, addonName+".toc")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "## Version:"); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// InstallWSE puts the exporter's latest release into AddOns. A release zip holds the addon's
// folder at its top; one that doesn't is unpacked into a folder of its own.
func InstallWSE(flavorPath string) (string, error) {
	rel, err := latestRelease(wseRepo)
	if err != nil {
		return "", err
	}
	a := rel.asset(func(n string) bool {
		l := strings.ToLower(n)
		return strings.HasSuffix(l, ".zip") && strings.Contains(l, "wowsimsexporter") && !strings.Contains(l, "nolib")
	})
	if a == nil {
		a = rel.asset(func(n string) bool { return strings.HasSuffix(strings.ToLower(n), ".zip") })
	}
	if a == nil {
		return "", fmt.Errorf("the WoWSims Exporter release %s has no zip", rel.Tag)
	}
	data, err := download(a.URL)
	if err != nil {
		return "", err
	}
	return rel.Tag, installAddonZip(data, addonsDir(flavorPath), wseAddon)
}

func installAddonZip(data []byte, addons, name string) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	topLevel := false
	for _, f := range zr.File {
		if strings.HasPrefix(strings.ReplaceAll(f.Name, "\\", "/"), name+"/") {
			topLevel = true
			break
		}
	}
	dest := addons
	if !topLevel {
		dest = filepath.Join(addons, name)
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	if _, err := unzipTo(data, dest, 0); err != nil {
		return err
	}
	if ok, _ := tocVersion(filepath.Join(addons, name), name); !ok {
		return fmt.Errorf("%s.toc is missing after unpacking", name)
	}
	return nil
}

// EnsureAddons installs what is missing and updates MonsterJamBiS when the app carries a newer one.
func EnsureAddons(bundle fs.FS, flavorPath string) []string {
	var notes []string
	st := AddonStatuses(flavorPath)
	if !st[0].Installed || st[0].Version != bundledVersion(bundle) {
		if _, err := InstallAddon(bundle, flavorPath); err != nil {
			notes = append(notes, "Couldn't install MonsterJamBiS: "+err.Error())
		} else if st[0].Installed {
			notes = append(notes, "Updated the MonsterJamBiS addon")
		} else {
			notes = append(notes, "Installed the MonsterJamBiS addon")
		}
	}
	if !st[1].Installed {
		if _, err := InstallWSE(flavorPath); err != nil {
			notes = append(notes, "Couldn't install WoWSims Exporter: "+err.Error())
		} else {
			notes = append(notes, "Installed the WoWSims Exporter addon")
		}
	}
	return notes
}
