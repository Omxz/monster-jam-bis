package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

const addonName = "MonsterJamBiS"

// A game client folder inside a WoW install, such as "World of Warcraft\_forever_".
type GameFlavor struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	HasAddon  bool   `json:"hasAddon"`
	AddonPath string `json:"addonPath"`
}

func addonDir(flavorPath string) string {
	return filepath.Join(flavorPath, "Interface", "AddOns", addonName)
}

func describeFlavor(path string) GameFlavor {
	dir := addonDir(path)
	_, err := os.Stat(filepath.Join(dir, addonName+".toc"))
	return GameFlavor{Path: path, Name: filepath.Base(path), HasAddon: err == nil, AddonPath: dir}
}

// isFlavor tells a client folder from the rest of the install: it holds the game's
// Interface or WTF folder, or a .exe.
func isFlavor(dir string) bool {
	for _, sub := range []string{"Interface", "WTF"} {
		if st, err := os.Stat(filepath.Join(dir, sub)); err == nil && st.IsDir() {
			return true
		}
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "*.exe"))
	return len(matches) > 0
}

// Flavors lists the client folders (_forever_, _classic_era_, _retail_, ...) under a WoW
// install folder. A path that is itself a client folder is returned as is.
func Flavors(root string) []GameFlavor {
	var out []GameFlavor
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() && strings.HasPrefix(name, "_") && strings.HasSuffix(name, "_") && isFlavor(filepath.Join(root, name)) {
			out = append(out, describeFlavor(filepath.Join(root, name)))
		}
	}
	if len(out) == 0 && isFlavor(root) {
		out = append(out, describeFlavor(root))
	}
	// Forever first, since that is the game this tool is for.
	sort.SliceStable(out, func(i, j int) bool {
		fi, fj := strings.Contains(out[i].Name, "forever"), strings.Contains(out[j].Name, "forever")
		if fi != fj {
			return fi
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// registryInstallPath reads the install folder the Battle.net launcher records.
func registryInstallPath() string {
	if runtime.GOOS != "windows" {
		return ""
	}
	for _, key := range []string{
		`HKLM\SOFTWARE\WOW6432Node\Blizzard Entertainment\World of Warcraft`,
		`HKLM\SOFTWARE\Blizzard Entertainment\World of Warcraft`,
	} {
		out, err := exec.Command("reg", "query", key, "/v", "InstallPath").Output()
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(out), "\n") {
			if i := strings.Index(line, "REG_SZ"); i >= 0 {
				p := strings.TrimSpace(line[i+len("REG_SZ"):])
				// The recorded path can point at a client folder such as _retail_.
				p = strings.TrimRight(p, `\/`)
				if b := filepath.Base(p); strings.HasPrefix(b, "_") && strings.HasSuffix(b, "_") {
					p = filepath.Dir(p)
				}
				return p
			}
		}
	}
	return ""
}

// CandidateRoots are the places a WoW install usually lives.
func CandidateRoots() []string {
	var roots []string
	if p := registryInstallPath(); p != "" {
		roots = append(roots, p)
	}
	if runtime.GOOS == "windows" {
		for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
			if v := os.Getenv(env); v != "" {
				roots = append(roots, filepath.Join(v, "World of Warcraft"))
			}
		}
		for _, drive := range []string{"C", "D", "E", "F", "G"} {
			roots = append(roots,
				drive+`:\World of Warcraft`,
				drive+`:\Games\World of Warcraft`,
				drive+`:\Program Files (x86)\World of Warcraft`,
				drive+`:\Program Files\World of Warcraft`,
				drive+`:\Battle.net\World of Warcraft`,
			)
		}
	} else {
		roots = append(roots, "/Applications/World of Warcraft")
	}
	seen := map[string]bool{}
	var out []string
	for _, r := range roots {
		key := strings.ToLower(filepath.Clean(r))
		if seen[key] {
			continue
		}
		seen[key] = true
		if st, err := os.Stat(r); err == nil && st.IsDir() {
			out = append(out, r)
		}
	}
	return out
}

func DetectFlavors() []GameFlavor {
	var out []GameFlavor
	for _, root := range CandidateRoots() {
		out = append(out, Flavors(root)...)
	}
	return out
}
