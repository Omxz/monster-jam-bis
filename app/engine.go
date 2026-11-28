package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// The sim engine is the WoWSims Forever app built from the Monster Jam fork: a local web server
// with the whole sim inside. The app downloads it, keeps it current and runs it hidden.

const (
	engineRepo = "Omxz/forever"
	enginePort = 47124
)

var engineAsset = "wowsimforever_" + runtime.GOOS + "_" + runtime.GOARCH + ".zip"

type EngineStatus struct {
	State   string `json:"state"` // missing, downloading, starting, ready, error
	Message string `json:"message,omitempty"`
	Version string `json:"version,omitempty"`
	URL     string `json:"url,omitempty"`
}

type Engine struct {
	mu     sync.Mutex
	dir    string
	port   int
	status EngineStatus
	cmd    *exec.Cmd
	items  map[int]ItemInfo
	once   sync.Once
}

func NewEngine(dataDir string) *Engine {
	return &Engine{dir: filepath.Join(dataDir, "engine"), port: enginePort, status: EngineStatus{State: "missing"}}
}

func (e *Engine) baseURL() string { return fmt.Sprintf("http://127.0.0.1:%d", e.port) }

func (e *Engine) exePath() string {
	name := "wowsimforever"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(e.dir, name)
}

func (e *Engine) Status() EngineStatus {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.status
}

func (e *Engine) set(state, msg string) {
	e.mu.Lock()
	e.status.State, e.status.Message = state, msg
	if state == "ready" {
		e.status.URL = e.baseURL()
	}
	e.mu.Unlock()
	if state == "error" {
		log.Printf("engine: %s", msg)
	}
}

func (e *Engine) installedVersion() string {
	b, err := os.ReadFile(filepath.Join(e.dir, "version.txt"))
	if err != nil {
		return ""
	}
	if _, err := os.Stat(e.exePath()); err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func (e *Engine) alive() bool {
	c := &http.Client{Timeout: 2 * time.Second}
	res, err := c.Get(e.baseURL() + "/version")
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == 200
}

// Start brings the engine up once; later calls return at once.
func (e *Engine) Start() {
	e.once.Do(func() { go e.run() })
}

func (e *Engine) run() {
	installed := e.installedVersion()
	e.mu.Lock()
	e.status.Version = installed
	e.mu.Unlock()

	// Download or update when GitHub has something newer. Offline, a copy already installed still runs.
	e.set("starting", "Looking for the newest sim engine")
	rel, err := latestRelease(engineRepo)
	if err == nil && rel.Tag != installed {
		if a := rel.asset(func(n string) bool { return n == engineAsset }); a != nil {
			e.set("downloading", fmt.Sprintf("Downloading the sim engine (%d MB)", a.Size>>20))
			if derr := e.install(a.URL, rel.Tag); derr != nil {
				if installed == "" {
					e.set("error", "Couldn't download the sim engine: "+derr.Error())
					return
				}
				log.Printf("engine update failed, keeping %s: %v", installed, derr)
			}
		} else if installed == "" {
			e.set("error", "The newest sim engine release has no "+engineAsset)
			return
		}
	} else if err != nil && installed == "" {
		e.set("error", "Couldn't reach GitHub to download the sim engine: "+err.Error())
		return
	}

	if e.alive() {
		// One is already running, from an earlier app session.
		e.set("ready", "")
		go e.loadItems()
		return
	}
	e.set("starting", "Starting the sim engine")
	cmd := exec.Command(e.exePath(), "-launch=false", "-nvc", fmt.Sprintf("-host=127.0.0.1:%d", e.port))
	cmd.Dir = e.dir
	hideWindow(cmd)
	if logf, err := os.Create(filepath.Join(e.dir, "engine.log")); err == nil {
		cmd.Stdout, cmd.Stderr = logf, logf
	}
	if err := cmd.Start(); err != nil {
		e.set("error", "Couldn't start the sim engine: "+err.Error())
		return
	}
	e.mu.Lock()
	e.cmd = cmd
	e.mu.Unlock()
	for i := 0; i < 120; i++ {
		if e.alive() {
			e.set("ready", "")
			go e.loadItems()
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	e.set("error", "The sim engine didn't start. See engine.log in "+e.dir)
}

func (e *Engine) install(url, tag string) error {
	data, err := download(url)
	if err != nil {
		return err
	}
	// A running engine holds its .exe open, so stop it before replacing it.
	e.Stop()
	if err := os.MkdirAll(e.dir, 0o755); err != nil {
		return err
	}
	if _, err := unzipTo(data, e.dir, 0); err != nil {
		return err
	}
	if _, err := os.Stat(e.exePath()); err != nil {
		return fmt.Errorf("the download holds no %s", filepath.Base(e.exePath()))
	}
	_ = os.Chmod(e.exePath(), 0o755)
	_ = os.Remove(filepath.Join(e.dir, "items.json"))
	e.mu.Lock()
	e.status.Version = tag
	e.mu.Unlock()
	return os.WriteFile(filepath.Join(e.dir, "version.txt"), []byte(tag), 0o644)
}

func (e *Engine) Stop() {
	e.mu.Lock()
	cmd := e.cmd
	e.cmd = nil
	e.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	}
}

// Items from the sim's database, for names, icons and where things drop.

type ItemInfo struct {
	Name    string `json:"name"`
	Icon    string `json:"icon"`
	Quality int    `json:"quality"`
	Source  string `json:"source,omitempty"`
}

var professionNames = map[int]string{1: "Alchemy", 2: "Blacksmithing", 3: "Enchanting", 4: "Engineering", 5: "Herbalism",
	6: "Inscription", 8: "Leatherworking", 9: "Mining", 10: "Skinning", 11: "Tailoring"}

// BuildItemIndex turns the sim's db.json into the little the app shows.
func BuildItemIndex(dbJSON []byte) (map[int]ItemInfo, error) {
	type src struct {
		Drop *struct {
			NpcID     int    `json:"npcId"`
			ZoneID    int    `json:"zoneId"`
			OtherName string `json:"otherName"`
		} `json:"drop"`
		Quest *struct {
			Name string `json:"name"`
		} `json:"quest"`
		SoldBy *struct {
			NpcName string `json:"npcName"`
			ZoneID  int    `json:"zoneId"`
		} `json:"soldBy"`
		Crafted *struct {
			Profession int `json:"profession"`
		} `json:"crafted"`
		PvP *struct{} `json:"pvp"`
		Rep *struct {
			RepFactionID int `json:"repFactionId"`
		} `json:"rep"`
	}
	var db struct {
		Items []struct {
			ID      int    `json:"id"`
			Name    string `json:"name"`
			Icon    string `json:"icon"`
			Quality int    `json:"quality"`
			Sources []src  `json:"sources"`
		} `json:"items"`
		Zones []struct {
			ID   int
			Name string
		} `json:"zones"`
		Npcs []struct {
			ID   int
			Name string
		} `json:"npcs"`
		Factions []struct {
			ID   int
			Name string
		} `json:"factions"`
	}
	if err := json.Unmarshal(dbJSON, &db); err != nil {
		return nil, err
	}
	zones, npcs, factions := map[int]string{}, map[int]string{}, map[int]string{}
	for _, z := range db.Zones {
		zones[z.ID] = z.Name
	}
	for _, n := range db.Npcs {
		npcs[n.ID] = n.Name
	}
	for _, f := range db.Factions {
		factions[f.ID] = f.Name
	}
	in := func(place string) string {
		if place == "" {
			return ""
		}
		return " in " + place
	}
	out := make(map[int]ItemInfo, len(db.Items))
	for _, it := range db.Items {
		info := ItemInfo{Name: it.Name, Icon: it.Icon, Quality: it.Quality}
		for _, s := range it.Sources {
			switch {
			case s.Drop != nil:
				who := npcs[s.Drop.NpcID]
				if who == "" {
					who = s.Drop.OtherName
				}
				if who == "" || who == "Trash" {
					info.Source = "Drops" + in(zones[s.Drop.ZoneID])
				} else {
					info.Source = who + in(zones[s.Drop.ZoneID])
				}
			case s.Quest != nil:
				info.Source = "Quest: " + s.Quest.Name
			case s.Crafted != nil:
				info.Source = "Crafted (" + professionNames[s.Crafted.Profession] + ")"
			case s.SoldBy != nil:
				info.Source = "Vendor: " + s.SoldBy.NpcName + in(zones[s.SoldBy.ZoneID])
			case s.Rep != nil:
				info.Source = "Reputation: " + factions[s.Rep.RepFactionID]
			case s.PvP != nil:
				info.Source = "PvP"
			}
			if info.Source != "" {
				break
			}
		}
		info.Source = strings.TrimSuffix(strings.TrimSpace(info.Source), ":")
		out[it.ID] = info
	}
	return out, nil
}

func (e *Engine) loadItems() {
	cache := filepath.Join(e.dir, "items.json")
	if data, err := os.ReadFile(cache); err == nil {
		var items map[int]ItemInfo
		if json.Unmarshal(data, &items) == nil && len(items) > 0 {
			e.mu.Lock()
			e.items = items
			e.mu.Unlock()
			return
		}
	}
	data, err := download(e.baseURL() + "/forever/assets/database/db.json")
	if err != nil {
		log.Printf("item database: %v", err)
		return
	}
	items, err := BuildItemIndex(data)
	if err != nil {
		log.Printf("item database: %v", err)
		return
	}
	e.mu.Lock()
	e.items = items
	e.mu.Unlock()
	if b, err := json.Marshal(items); err == nil {
		_ = os.WriteFile(cache, b, 0o644)
	}
}

func (e *Engine) Items(ids []int) map[int]ItemInfo {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := map[int]ItemInfo{}
	for _, id := range ids {
		if it, ok := e.items[id]; ok {
			out[id] = it
		}
	}
	return out
}
