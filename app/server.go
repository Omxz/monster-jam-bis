package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func decode(r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 256<<10)
	return json.NewDecoder(r.Body).Decode(v)
}

// The page and its calls carry a per-run token, so other web pages can't drive the app
// through its local port.
func (a *App) authorized(r *http.Request) bool {
	return r.Header.Get("X-Token") == a.token
}

func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	page, _ := fs.Sub(webFS, "web")
	files := http.FileServer(http.FS(page))
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		// The sim runs in a frame from the engine's own port; item icons come from Wowhead's image host.
		w.Header().Set("Content-Security-Policy", fmt.Sprintf(
			"default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; img-src 'self' data: https://wow.zamimg.com; frame-src http://127.0.0.1:%d; connect-src 'self'", enginePort))
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
	api := func(pattern string, h func(http.ResponseWriter, *http.Request)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if !a.authorized(r) {
				fail(w, http.StatusForbidden, fmt.Errorf("this page is out of date: close it and open Monster Jam again"))
				return
			}
			a.mu.Lock()
			a.lastPing = time.Now()
			a.mu.Unlock()
			h(w, r)
		})
	}
	api("GET /api/state", a.handleState)
	api("POST /api/settings", a.handleSettings)
	api("GET /api/character", a.handleCharacter)
	api("POST /api/bis", a.handleBis)
	api("POST /api/inbox/remove", a.handleRemove)
	api("POST /api/items", a.handleItems)
	api("POST /api/addons/install", a.handleInstallAddons)
	api("POST /api/restart", func(w http.ResponseWriter, r *http.Request) {
		a.updater.RequestRestart()
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		go func() { time.Sleep(300 * time.Millisecond); a.Quit() }()
	})
	api("POST /api/quit", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		go func() { time.Sleep(300 * time.Millisecond); a.Quit() }()
	})
	return mux
}

type MyList struct {
	GuildList
	Pending bool   `json:"pending"` // waiting in the addon's inbox for the next login
	InboxID string `json:"inboxId,omitempty"`
}

type stateResponse struct {
	Version    string        `json:"version"`
	Update     UpdateStatus  `json:"update"`
	FlavorPath string        `json:"flavorPath"`
	Flavors    []GameFlavor  `json:"flavors"`
	Autostart  bool          `json:"autostart"`
	Engine     EngineStatus  `json:"engine"`
	SimOrigin  string        `json:"simOrigin"`
	AppOrigin  string        `json:"appOrigin"`
	Addons     []AddonStatus `json:"addons"`
	Notes      []string      `json:"notes"`
	Characters []Character   `json:"characters"`
	Guild      []GuildList   `json:"guild"`
	Mine       []MyList      `json:"mine"`
	Problems   []string      `json:"problems,omitempty"`
}

func (a *App) handleState(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	flavor := a.cfg.FlavorPath
	notes := append([]string{}, a.notes...)
	a.mu.Unlock()

	s := stateResponse{
		Version: version, Update: a.updater.Status(), FlavorPath: flavor, Flavors: DetectFlavors(),
		Autostart: autostartEnabled(), Engine: a.engine.Status(),
		SimOrigin: fmt.Sprintf("http://127.0.0.1:%d", enginePort), AppOrigin: fmt.Sprintf("http://127.0.0.1:%d", appPort),
		Notes: notes, Characters: []Character{}, Guild: []GuildList{}, Mine: []MyList{},
	}
	if s.Flavors == nil {
		s.Flavors = []GameFlavor{}
	}
	s.Addons = []AddonStatus{}
	if flavor == "" {
		writeJSON(w, http.StatusOK, s)
		return
	}
	s.Addons = AddonStatuses(flavor)
	gd := ReadGame(flavor)
	s.Characters, s.Guild, s.Problems = gd.Characters, gd.Guild, gd.Problems

	// Your lists: shared ones from the addon's data, and ones still waiting in its inbox.
	mine := map[string]bool{}
	for _, c := range gd.Characters {
		mine[c.Key] = true
	}
	for _, g := range gd.Guild {
		if mine[g.Owner] {
			s.Mine = append(s.Mine, MyList{GuildList: g})
		}
	}
	if inbox, err := ReadInbox(addonDir(flavor)); err == nil {
		for _, e := range inbox {
			if gd.Processed[e.ID] {
				continue
			}
			list, err := ParseBis(e.Bis)
			if err != nil {
				continue
			}
			m := MyList{Pending: true, InboxID: e.ID}
			m.Name, m.Owner, m.Class, m.Spec, m.Label = e.Char, e.Char, strings.ToLower(list.Class), list.Spec, e.Label
			for _, c := range gd.Characters {
				if strings.EqualFold(c.Name, e.Char) {
					m.Owner = c.Key
				}
			}
			for _, it := range list.Items {
				m.Items = append(m.Items, ListItem{Slot: it.Slot, ID: it.ID, Enchant: it.Enchant, Suffix: it.Suffix})
			}
			s.Mine = append(s.Mine, m)
		}
	}
	writeJSON(w, http.StatusOK, s)
}

func (a *App) handleSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FlavorPath *string `json:"flavorPath"`
		Autostart  *bool   `json:"autostart"`
	}
	if err := decode(r, &req); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	if req.FlavorPath != nil {
		path := strings.Trim(strings.TrimSpace(*req.FlavorPath), `"`)
		if st, err := os.Stat(path); err != nil || !st.IsDir() {
			fail(w, http.StatusBadRequest, fmt.Errorf("folder not found: %s", path))
			return
		}
		// A WoW install folder was given: take its Forever client folder when it has one.
		if fl := Flavors(path); len(fl) > 0 && !strings.EqualFold(filepath.Clean(fl[0].Path), filepath.Clean(path)) {
			path = fl[0].Path
		}
		a.mu.Lock()
		a.cfg.FlavorPath = path
		err := a.save()
		a.mu.Unlock()
		if err != nil {
			fail(w, http.StatusInternalServerError, err)
			return
		}
		go func() {
			for _, n := range EnsureAddons(a.addon, path) {
				a.note(n)
			}
		}()
	}
	if req.Autostart != nil {
		if err := setAutostart(*req.Autostart); err != nil {
			fail(w, http.StatusInternalServerError, err)
			return
		}
	}
	a.handleState(w, r)
}

func (a *App) flavor() (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cfg.FlavorPath == "" {
		return "", fmt.Errorf("pick your WoW Forever folder in Settings first")
	}
	return a.cfg.FlavorPath, nil
}

func (a *App) handleCharacter(w http.ResponseWriter, r *http.Request) {
	flavor, err := a.flavor()
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	key := r.URL.Query().Get("key")
	for _, c := range ReadGame(flavor).Characters {
		if c.Key == key {
			writeJSON(w, http.StatusOK, map[string]any{"character": c, "export": c.Export})
			return
		}
	}
	fail(w, http.StatusNotFound, fmt.Errorf("no saved data for %s: log in on that character once with WoWSims Exporter installed", key))
}

func (a *App) handleBis(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Key   string `json:"key"`
		Label string `json:"label"`
		Bis   string `json:"bis"`
	}
	if err := decode(r, &req); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	flavor, err := a.flavor()
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	name := strings.SplitN(req.Key, "-", 2)[0]
	dir := addonDir(flavor)
	if _, err := os.Stat(filepath.Join(dir, addonName+".toc")); err != nil {
		if _, err := InstallAddon(a.addon, flavor); err != nil {
			fail(w, http.StatusInternalServerError, fmt.Errorf("the addon isn't installed and installing it failed: %w", err))
			return
		}
	}
	// Several specs share one sim page (the Warlock page covers all three), and that page calls
	// its spec after the class. The character's own spec names the list instead.
	if list, err := ParseBis(req.Bis); err == nil && strings.EqualFold(list.Spec, list.Class) {
		for _, c := range ReadGame(flavor).Characters {
			if c.Key == req.Key && c.Spec != "" {
				list.Spec = specTitle(c.Spec)
				req.Bis = list.Normalized()
			}
		}
	}
	// One waiting list per character and spec: a newer save replaces the older one.
	if list, err := ParseBis(req.Bis); err == nil {
		if inbox, err := ReadInbox(dir); err == nil {
			processed := ReadGame(flavor).Processed
			for _, e := range inbox {
				if processed[e.ID] || !strings.EqualFold(e.Char, name) {
					continue
				}
				if old, err := ParseBis(e.Bis); err == nil && old.Spec == list.Spec {
					_ = RemoveFromInbox(dir, e.ID)
				}
			}
		}
	}
	entry, err := AddToInbox(dir, name, req.Label, req.Bis)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

func (a *App) handleRemove(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if err := decode(r, &req); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	flavor, err := a.flavor()
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	if err := RemoveFromInbox(addonDir(flavor), req.ID); err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleItems(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []int `json:"ids"`
	}
	if err := decode(r, &req); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	if len(req.IDs) > 2000 {
		req.IDs = req.IDs[:2000]
	}
	writeJSON(w, http.StatusOK, a.engine.Items(req.IDs))
}

func (a *App) handleInstallAddons(w http.ResponseWriter, r *http.Request) {
	flavor, err := a.flavor()
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	var notes []string
	if _, err := InstallAddon(a.addon, flavor); err != nil {
		notes = append(notes, "MonsterJamBiS: "+err.Error())
	}
	if tag, err := InstallWSE(flavor); err != nil {
		notes = append(notes, "WoWSims Exporter: "+err.Error())
	} else {
		notes = append(notes, "WoWSims Exporter "+tag+" installed")
	}
	for _, n := range notes {
		a.note(n)
	}
	a.handleState(w, r)
}

// specTitle turns the exporter's spec name ("holy_disc") into a list name ("Holy Disc").
func specTitle(spec string) string {
	words := strings.Fields(strings.ReplaceAll(spec, "_", " "))
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}
