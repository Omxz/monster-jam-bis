package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const aff = "MJBIS1;Warlock;Affliction;1:16929:2588:0;2:18814:0:0;11:19147:0:1200;16:17103:2504:0"

func TestParseBis(t *testing.T) {
	l, err := ParseBis("  " + aff + ";\n")
	if err != nil {
		t.Fatal(err)
	}
	if l.Class != "Warlock" || l.Spec != "Affliction" || len(l.Items) != 4 {
		t.Fatalf("got %+v", l)
	}
	if l.Items[2].Slot != 11 || l.Items[2].Suffix != 1200 || l.Items[2].SlotName != "Finger 1" {
		t.Fatalf("ring: %+v", l.Items[2])
	}
	if got := l.Normalized(); got != aff {
		t.Fatalf("normalized %q", got)
	}
	short, err := ParseBis("MJBIS1;Mage;Fire;1:16914")
	if err != nil || short.Items[0].Enchant != 0 {
		t.Fatalf("short form: %v %+v", err, short)
	}
	dup, _ := ParseBis("MJBIS1;Mage;Fire;1:100;1:200")
	if len(dup.Items) != 1 || dup.Items[0].ID != 200 {
		t.Fatalf("a repeated slot keeps the last item: %+v", dup.Items)
	}
	for _, bad := range []string{"", "hello", "MJBIS1;Mage;Fire", "MJBIS1;Mage;Fire;99:1:0:0", "MJBIS1;Mage;Fire;1:x:0:0", "MJBIS1;;Fire;1:1:0:0", "MJBIS1;Mage;Fire;1:-5:0:0"} {
		if _, err := ParseBis(bad); err == nil {
			t.Errorf("%q should fail", bad)
		}
	}
}

func TestLuaQuote(t *testing.T) {
	if got := luaQuote("a\"b\\c\nd\x01é"); got != `"a\"b\\c\010d\001é"` {
		t.Fatalf("got %s", got)
	}
}

func TestInboxWriteReadRemove(t *testing.T) {
	dir := t.TempDir()
	e, err := AddToInbox(dir, " Sebastian ", "Phase 1; raid", aff)
	if err != nil {
		t.Fatal(err)
	}
	if e.Char != "Sebastian" || e.Label != "Phase 1  raid" || e.Spec != "Affliction" || e.Items != 4 {
		t.Fatalf("entry %+v", e)
	}
	if _, err := AddToInbox(dir, "", "", aff); err == nil {
		t.Fatal("a missing character name should fail")
	}
	if _, err := AddToInbox(dir, "Seb", "", "junk"); err == nil {
		t.Fatal("a bad string should fail")
	}
	entries, _ := ReadInbox(dir)
	if len(entries) != 1 {
		t.Fatalf("entries %d", len(entries))
	}
	lua, _ := os.ReadFile(filepath.Join(dir, inboxLua))
	if !strings.Contains(string(lua), `char = "Sebastian"`) || !strings.Contains(string(lua), aff) {
		t.Fatalf("Inbox.lua:\n%s", lua)
	}
	if err := RemoveFromInbox(dir, e.ID); err != nil {
		t.Fatal(err)
	}
	entries, _ = ReadInbox(dir)
	if len(entries) != 0 {
		t.Fatal("not removed")
	}
}

func TestInboxKeepsTheNewestFifty(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < maxInbox+5; i++ {
		if _, err := AddToInbox(dir, "Seb", "", aff); err != nil {
			t.Fatal(err)
		}
	}
	entries, _ := ReadInbox(dir)
	if len(entries) != maxInbox {
		t.Fatalf("kept %d", len(entries))
	}
}

// The addon must be able to load what the app writes. Runs the real addon code in Lua 5.1.
func TestAddonImportsTheInbox(t *testing.T) {
	luaBin, err := exec.LookPath("lua5.1")
	if err != nil {
		t.Skip("lua5.1 not installed")
	}
	dir := t.TempDir()
	if _, err := AddToInbox(dir, "Sebastian", `Odd "label" \ é`, aff); err != nil {
		t.Fatal(err)
	}
	if _, err := AddToInbox(dir, "Anna", "", "MJBIS1;Mage;Fire;1:16914:2588:0"); err != nil {
		t.Fatal(err)
	}
	addon, _ := filepath.Abs("../addon/MonsterJamBiS")
	script := `
		local ns = {}
		assert(loadfile(ADDON .. "/Codec.lua"))("MonsterJamBiS", ns)
		assert(loadfile(INBOX))()
		assert(#MonsterJamBiS_Inbox.entries == 2, "entries")
		for _, e in ipairs(MonsterJamBiS_Inbox.entries) do
			local list = assert(ns.ParseBis(e.bis))
			print(e.char .. "|" .. list.spec .. "|" .. e.label)
		end`
	cmd := exec.Command(luaBin, "-e", "ADDON=[["+addon+"]] INBOX=[["+filepath.Join(dir, inboxLua)+"]]", "-e", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("lua: %v\n%s", err, out)
	}
	want := "Sebastian|Affliction|Odd  label    é\nAnna|Fire|\n"
	if string(out) != want {
		t.Fatalf("lua printed %q, want %q", out, want)
	}
}

func makeFlavor(t *testing.T, root, name string) string {
	p := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Join(p, "Interface", "AddOns"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestFlavorsPutsForeverFirst(t *testing.T) {
	root := t.TempDir()
	makeFlavor(t, root, "_retail_")
	makeFlavor(t, root, "_forever_")
	_ = os.MkdirAll(filepath.Join(root, "_notgame_"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "Data"), 0o755)
	fl := Flavors(root)
	if len(fl) != 2 || fl[0].Name != "_forever_" || fl[1].Name != "_retail_" {
		t.Fatalf("got %+v", fl)
	}
	// A client folder given directly is used as is.
	direct := Flavors(fl[0].Path)
	if len(direct) != 1 || direct[0].Path != fl[0].Path {
		t.Fatalf("direct %+v", direct)
	}
}

func bundleFS(t *testing.T) fs.FS {
	b, err := fs.Sub(addonFS, "addonfiles/"+addonName)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fs.Stat(b, addonName+".toc"); err != nil {
		t.Fatalf("the addon isn't bundled; run make bundle: %v", err)
	}
	return b
}

func TestInstallAddonKeepsQueuedLists(t *testing.T) {
	flavor := makeFlavor(t, t.TempDir(), "_forever_")
	dir, err := InstallAddon(bundleFS(t), flavor)
	if err != nil {
		t.Fatal(err)
	}
	if !describeFlavor(flavor).HasAddon {
		t.Fatal("not installed")
	}
	if _, err := AddToInbox(dir, "Seb", "", aff); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallAddon(bundleFS(t), flavor); err != nil {
		t.Fatal(err)
	}
	lua, _ := os.ReadFile(filepath.Join(dir, inboxLua))
	if !strings.Contains(string(lua), aff) {
		t.Fatal("an update dropped the queued list")
	}
}

func TestServerFlow(t *testing.T) {
	flavor := makeFlavor(t, t.TempDir(), "_forever_")
	app := &App{configPath: filepath.Join(t.TempDir(), "config.json"), token: "secret", addon: bundleFS(t), quit: make(chan struct{})}
	srv := httptest.NewServer(app.routes())
	defer srv.Close()

	do := func(method, path, token string, body any) (int, map[string]any) {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req, _ := http.NewRequest(method, srv.URL+path, &buf)
		req.Header.Set("X-Token", token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}

	if code, _ := do("GET", "/api/state", "wrong", nil); code != http.StatusForbidden {
		t.Fatalf("no token: %d", code)
	}
	if code, out := do("POST", "/api/flavor", "secret", map[string]string{"path": filepath.Dir(flavor)}); code != 200 || out["flavorPath"] != flavor {
		t.Fatalf("flavor: %d %v", code, out)
	}
	if code, out := do("POST", "/api/preview", "secret", map[string]string{"bis": "nope"}); code != 400 || out["error"] == nil {
		t.Fatalf("preview of a bad string: %d %v", code, out)
	}
	// Send installs the addon when it is missing.
	code, out := do("POST", "/api/send", "secret", map[string]string{"char": "Sebastian", "label": "P1", "bis": aff})
	if code != 200 {
		t.Fatalf("send: %d %v", code, out)
	}
	inbox := out["inbox"].([]any)
	if len(inbox) != 1 || out["charName"] != "Sebastian" || !describeFlavor(flavor).HasAddon {
		t.Fatalf("after send: %v", out)
	}
	id := inbox[0].(map[string]any)["id"].(string)
	if code, out := do("POST", "/api/remove", "secret", map[string]string{"id": id}); code != 200 || len(out["inbox"].([]any)) != 0 {
		t.Fatalf("remove: %d %v", code, out)
	}
	// The saved choice outlives the app.
	app2 := &App{configPath: app.configPath}
	app2.load()
	if app2.cfg.FlavorPath != flavor || app2.cfg.CharName != "Sebastian" {
		t.Fatalf("config %+v", app2.cfg)
	}
}
