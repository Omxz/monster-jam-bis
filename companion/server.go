package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

type stateResponse struct {
	Version    string       `json:"version"`
	Flavors    []GameFlavor `json:"flavors"`
	FlavorPath string       `json:"flavorPath"`
	Selected   *GameFlavor  `json:"selected"`
	CharName   string       `json:"charName"`
	Inbox      []InboxEntry `json:"inbox"`
	Error      string       `json:"error,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

// The page and its calls carry a per-run token, so other web pages can't drive the app
// through the local port.
func (a *App) authorized(r *http.Request) bool {
	return r.Header.Get("X-Token") == a.token
}

func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		page, _ := webFS.ReadFile("web/index.html")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src 'self' data:")
		_, _ = w.Write(page)
	})
	api := func(pattern string, h func(http.ResponseWriter, *http.Request)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if !a.authorized(r) {
				fail(w, http.StatusForbidden, fmt.Errorf("bad token: reopen the page from the link in the app window"))
				return
			}
			a.mu.Lock()
			defer a.mu.Unlock()
			h(w, r)
		})
	}
	api("GET /api/state", a.handleState)
	api("POST /api/flavor", a.handleFlavor)
	api("POST /api/install", a.handleInstall)
	api("POST /api/send", a.handleSend)
	api("POST /api/remove", a.handleRemove)
	api("POST /api/preview", a.handlePreview)
	api("POST /api/quit", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		close(a.quit)
	})
	return mux
}

func (a *App) state() stateResponse {
	s := stateResponse{Version: version, Flavors: DetectFlavors(), FlavorPath: a.cfg.FlavorPath, CharName: a.cfg.CharName, Inbox: []InboxEntry{}}
	if a.cfg.FlavorPath != "" {
		f := describeFlavor(a.cfg.FlavorPath)
		s.Selected = &f
		known := false
		for _, x := range s.Flavors {
			if strings.EqualFold(filepath.Clean(x.Path), filepath.Clean(f.Path)) {
				known = true
			}
		}
		if !known {
			s.Flavors = append(s.Flavors, f)
		}
		if f.HasAddon {
			inbox, err := ReadInbox(f.AddonPath)
			if err != nil {
				s.Error = err.Error()
			} else {
				s.Inbox = inbox
			}
		}
	} else if len(s.Flavors) > 0 {
		// Nothing picked yet: suggest the first, Forever when there is one.
		f := s.Flavors[0]
		s.Selected = &f
		s.FlavorPath = f.Path
	}
	return s
}

func decode(r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 64<<10)
	return json.NewDecoder(r.Body).Decode(v)
}

func (a *App) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.state())
}

func (a *App) handleFlavor(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if err := decode(r, &req); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	path := strings.Trim(strings.TrimSpace(req.Path), `"`)
	if st, err := os.Stat(path); err != nil || !st.IsDir() {
		fail(w, http.StatusBadRequest, fmt.Errorf("folder not found: %s", path))
		return
	}
	// A WoW install folder was given: take its Forever client folder when it has one.
	if fl := Flavors(path); len(fl) > 0 && !strings.EqualFold(filepath.Clean(fl[0].Path), filepath.Clean(path)) {
		path = fl[0].Path
	}
	a.cfg.FlavorPath = path
	if err := a.save(); err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, a.state())
}

func (a *App) selectedFlavor() (string, error) {
	path := a.cfg.FlavorPath
	if path == "" {
		if s := a.state(); s.Selected != nil {
			path = s.Selected.Path
			a.cfg.FlavorPath = path
			_ = a.save()
		}
	}
	if path == "" {
		return "", fmt.Errorf("pick your WoW Forever folder first")
	}
	return path, nil
}

func (a *App) handleInstall(w http.ResponseWriter, r *http.Request) {
	path, err := a.selectedFlavor()
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	if _, err := InstallAddon(a.addon, path); err != nil {
		fail(w, http.StatusInternalServerError, fmt.Errorf("installing the addon: %w", err))
		return
	}
	writeJSON(w, http.StatusOK, a.state())
}

func (a *App) handlePreview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Bis string `json:"bis"`
	}
	if err := decode(r, &req); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	list, err := ParseBis(req.Bis)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (a *App) handleSend(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Char  string `json:"char"`
		Label string `json:"label"`
		Bis   string `json:"bis"`
	}
	if err := decode(r, &req); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	path, err := a.selectedFlavor()
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	dir := addonDir(path)
	if _, err := os.Stat(filepath.Join(dir, addonName+".toc")); err != nil {
		if _, err := InstallAddon(a.addon, path); err != nil {
			fail(w, http.StatusInternalServerError, fmt.Errorf("the addon isn't installed and installing it failed: %w", err))
			return
		}
	}
	if _, err := AddToInbox(dir, req.Char, req.Label, req.Bis); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	a.cfg.CharName = cleanText(req.Char, 64)
	_ = a.save()
	writeJSON(w, http.StatusOK, a.state())
}

func (a *App) handleRemove(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if err := decode(r, &req); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	path, err := a.selectedFlavor()
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	if err := RemoveFromInbox(addonDir(path), req.ID); err != nil && !os.IsNotExist(err) {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, a.state())
}
