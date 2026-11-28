// Monster Jam BiS companion: puts BiS strings from WoWSims into the MonsterJamBiS addon and
// installs or updates the addon. It serves a small page on 127.0.0.1 and opens it in the browser.
package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

var version = "dev"

//go:embed web/index.html
var webFS embed.FS

// The addon files, copied in by the build (see the makefile).
//
//go:embed all:addonfiles
var addonFS embed.FS

type Config struct {
	FlavorPath string `json:"flavorPath"`
	CharName   string `json:"charName"`
}

type App struct {
	mu         sync.Mutex
	cfg        Config
	configPath string
	token      string
	addon      fs.FS
	quit       chan struct{}
}

func configPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "MonsterJamBiS", "config.json")
}

func (a *App) load() {
	data, err := os.ReadFile(a.configPath)
	if err == nil {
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

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

func randomToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func main() {
	port := flag.Int("port", 0, "port to serve the page on (0 picks a free one)")
	noBrowser := flag.Bool("no-browser", false, "don't open the browser")
	flag.Parse()

	bundle, err := fs.Sub(addonFS, "addonfiles/"+addonName)
	if err != nil {
		log.Fatal(err)
	}
	app := &App{configPath: configPath(), token: randomToken(), addon: bundle, quit: make(chan struct{})}
	app.load()

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		log.Fatal(err)
	}
	url := fmt.Sprintf("http://%s/?t=%s", ln.Addr().String(), app.token)
	srv := &http.Server{Handler: app.routes(), ReadHeaderTimeout: 10 * time.Second}

	fmt.Printf("Monster Jam BiS companion %s\n\n", version)
	fmt.Printf("Open this page if it didn't open by itself:\n  %s\n\n", url)
	fmt.Println("Close this window (or press Quit on the page) to stop.")
	if !*noBrowser {
		openBrowser(url)
	}
	go func() {
		<-app.quit
		time.Sleep(300 * time.Millisecond)
		_ = srv.Close()
	}()
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
