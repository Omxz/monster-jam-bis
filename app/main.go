// Monster Jam: the guild's desktop app. It reads your characters from the game, runs the
// WoWSims Forever engine for simming, and hands the BiS you settle on to the MonsterJamBiS addon,
// which shares it with the guild.
package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

var version = "dev"

const appPort = 47123

//go:embed web
var webFS embed.FS

// The addon files, copied in by the build (see the makefile).
//
//go:embed all:addonfiles
var addonFS embed.FS

type Config struct {
	FlavorPath string `json:"flavorPath"`
}

type App struct {
	mu         sync.Mutex
	cfg        Config
	configPath string
	dataDir    string
	token      string
	addon      fs.FS
	engine     *Engine
	updater    *Updater
	notes      []string
	lastPing   time.Time
	quit       chan struct{}
	quitOnce   sync.Once
}

func appDirs() (configDir, dataDir string) {
	c, err := os.UserConfigDir()
	if err != nil {
		c = "."
	}
	d, err := os.UserCacheDir()
	if err != nil {
		d = c
	}
	return filepath.Join(c, "MonsterJam"), filepath.Join(d, "MonsterJam")
}

func (a *App) load() {
	if data, err := os.ReadFile(a.configPath); err == nil {
		_ = json.Unmarshal(data, &a.cfg)
	}
}

func (a *App) save() error {
	if err := os.MkdirAll(filepath.Dir(a.configPath), 0o755); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(a.cfg, "", "  ")
	return os.WriteFile(a.configPath, data, 0o644)
}

func (a *App) Quit() {
	a.quitOnce.Do(func() { close(a.quit) })
}

func (a *App) note(msg string) {
	a.mu.Lock()
	a.notes = append(a.notes, msg)
	if len(a.notes) > 8 {
		a.notes = a.notes[len(a.notes)-8:]
	}
	a.mu.Unlock()
	log.Print(msg)
}

func randomToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// The running instance leaves its address and token here, so starting the app again opens a
// window onto it instead of a second copy.
type instanceFile struct {
	URL string `json:"url"`
}

func (a *App) instancePath() string { return filepath.Join(a.dataDir, "instance.json") }

func openWindow(dataDir, url string) (*exec.Cmd, error) {
	if edge := edgePath(); edge != "" {
		cmd := exec.Command(edge,
			"--app="+url,
			"--user-data-dir="+filepath.Join(dataDir, "window"),
			"--window-size=1360,900",
			"--no-first-run", "--no-default-browser-check",
		)
		if err := cmd.Start(); err == nil {
			return cmd, nil
		}
	}
	return nil, openDefaultBrowser(url)
}

// pickFlavor chooses a WoW client folder when none is saved: Forever first.
func (a *App) pickFlavor() {
	if a.cfg.FlavorPath != "" {
		if _, err := os.Stat(a.cfg.FlavorPath); err == nil {
			return
		}
	}
	if fl := DetectFlavors(); len(fl) > 0 {
		a.cfg.FlavorPath = fl[0].Path
		_ = a.save()
	}
}

func main() {
	background := flag.Bool("background", false, "update the addons and the sim engine, then exit (used when starting with Windows)")
	noWindow := flag.Bool("no-window", false, "serve the app without opening a window")
	flag.Parse()

	configDir, dataDir := appDirs()
	_ = os.MkdirAll(dataDir, 0o755)
	if f, err := os.OpenFile(filepath.Join(dataDir, "app.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644); err == nil {
		log.SetOutput(io.MultiWriter(f, os.Stderr))
	}
	log.Printf("Monster Jam %s", version)

	bundle, err := fs.Sub(addonFS, "addonfiles/"+addonName)
	if err != nil {
		log.Fatal(err)
	}
	app := &App{
		configPath: filepath.Join(configDir, "config.json"), dataDir: dataDir, token: randomToken(),
		addon: bundle, engine: NewEngine(dataDir), quit: make(chan struct{}), lastPing: time.Now(),
	}
	app.updater = NewUpdater(dataDir)
	app.updater.Cleanup()
	app.load()
	app.pickFlavor()

	if *background {
		if app.cfg.FlavorPath != "" {
			for _, n := range EnsureAddons(bundle, app.cfg.FlavorPath) {
				log.Print(n)
			}
		}
		app.updater.Check(true)
		return
	}

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", appPort))
	if err != nil {
		// Already running: open a window onto that one.
		var inst instanceFile
		if data, rerr := os.ReadFile(app.instancePath()); rerr == nil && json.Unmarshal(data, &inst) == nil && inst.URL != "" {
			if _, werr := openWindow(dataDir, inst.URL); werr == nil {
				return
			}
		}
		log.Fatalf("Monster Jam is already running, or port %d is taken: %v", appPort, err)
	}
	url := fmt.Sprintf("http://127.0.0.1:%d/?t=%s", appPort, app.token)
	if data, err := json.Marshal(instanceFile{URL: url}); err == nil {
		_ = os.WriteFile(app.instancePath(), data, 0o600)
	}

	app.engine.Start()
	go func() {
		if app.cfg.FlavorPath != "" {
			for _, n := range EnsureAddons(bundle, app.cfg.FlavorPath) {
				app.note(n)
			}
		}
		app.updater.Check(false)
	}()

	srv := &http.Server{Handler: app.routes(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()
	log.Printf("Serving %s", url)

	if !*noWindow {
		cmd, err := openWindow(dataDir, url)
		if err != nil {
			log.Printf("couldn't open a window: %v", err)
		}
		go app.watchWindow(cmd)
	}

	<-app.quit
	app.engine.Stop()
	_ = os.Remove(app.instancePath())
	_ = srv.Close()
	app.updater.RestartIfReady()
}

// watchWindow quits when the window is gone: the window process ended, or the page stopped
// checking in (a browser tab that was closed).
func (a *App) watchWindow(cmd *exec.Cmd) {
	if cmd != nil {
		_ = cmd.Wait()
		// Edge can hand the window to a process it already had; then the page's pings decide.
	}
	for {
		time.Sleep(5 * time.Second)
		a.mu.Lock()
		idle := time.Since(a.lastPing)
		a.mu.Unlock()
		if idle > 45*time.Second {
			log.Print("the window is closed; quitting")
			a.Quit()
			return
		}
	}
}
