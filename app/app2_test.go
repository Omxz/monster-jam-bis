package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseSavedVariables(t *testing.T) {
	src := "\ufeff" + `
WSEDB = {
	["profiles"] = {
		["Default"] = {
			["savedCharacters"] = {
				{
					["data"] = "{\"name\":\"Seb\",\"x\":\"a\\\\b\"}",
					["timestamp"] = 1764000000,
				}, -- [1]
			},
			["autoSaveEnabled"] = true,
		},
	},
}
MonsterJamBiSDB = {
	["entries"] = {
		["Seb-Realm#Affliction"] = {
			["items"] = {
				[16] = { ["id"] = 17103, ["enchant"] = 2504, ["suffix"] = 0 },
				[1] = { ["id"] = 16929, ["enchant"] = 0, ["suffix"] = 0 },
			},
			["ts"] = 1.7e9,
			["neg"] = -3.5,
			["deleted"] = nil,
			["hex"] = 0x1F,
		},
	},
	plain = 'single \'quoted\'\065',
	list = { "a", "b"; "c", },
}
`
	sv, err := ParseSavedVariables(src)
	if err != nil {
		t.Fatal(err)
	}
	wse := sv["WSEDB"].(*LuaTable)
	saved := wse.Table("profiles").Table("Default").Table("savedCharacters")
	if len(saved.Array) != 1 {
		t.Fatalf("saved %+v", saved)
	}
	first := saved.Array[0].(*LuaTable)
	if first.String("data") != `{"name":"Seb","x":"a\\b"}` || first.Number("timestamp") != 1764000000 {
		t.Fatalf("entry %q %v", first.String("data"), first.Number("timestamp"))
	}
	if !wse.Table("profiles").Table("Default").Bool("autoSaveEnabled") {
		t.Fatal("bool")
	}
	db := sv["MonsterJamBiSDB"].(*LuaTable)
	e := db.Table("entries").Table("Seb-Realm#Affliction")
	if e.Number("ts") != 1.7e9 || e.Number("neg") != -3.5 || e.Number("hex") != 31 || e.Get("deleted") != nil {
		t.Fatalf("numbers %+v", e.Map)
	}
	items := e.Table("items")
	// [1] goes into the array part, [16] stays keyed.
	if items.Table("1").Number("id") != 16929 || items.Table("16").Number("id") != 17103 {
		t.Fatalf("items %+v", items)
	}
	if db.String("plain") != "single 'quoted'A" {
		t.Fatalf("plain %q", db.String("plain"))
	}
	if l := db.Table("list"); len(l.Array) != 3 || l.Array[2] != "c" {
		t.Fatalf("list %+v", l)
	}
	for _, bad := range []string{`X = {`, `X = "open`, `= 1`, `X = {[1] 2}`, `X = @`} {
		if _, err := ParseSavedVariables(bad); err == nil {
			t.Errorf("%q should fail", bad)
		}
	}
}

func TestSimPage(t *testing.T) {
	for _, c := range [][3]string{
		{"warlock", "affliction", "warlock/dps"},
		{"druid", "feral", "druid/feralcat"},
		{"druid", "feral_bear", "druid/feralbear"},
		{"priest", "holy_disc", "priest/healer"},
		{"priest", "shadow", "priest/dps"},
		{"WARRIOR", "protection", "warrior/protection"},
		{"paladin", "retribution", "paladin/retribution"},
		{"hunter", "marksman", "hunter/dps"},
		{"shaman", "enhancement", "shaman/enhancement"},
		{"mage", "", "mage/dps"},
	} {
		if got := SimPage(c[0], c[1]); got != c[2] {
			t.Errorf("SimPage(%s, %s) = %s, want %s", c[0], c[1], got, c[2])
		}
	}
}

const wseExport = `{"version":"1.2","flavor":"forever","name":"Seb","realm":"Living Flame","race":"Human","class":"warlock","level":60,"spec":"affliction","talents":"0505-","gear":{"items":[{"id":16929},null,{"id":17103,"enchant":2504}]}}`

func luaString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// makeGame writes the files the game would: a client folder with an account holding both addons' saved data.
func makeGame(t *testing.T) string {
	flavor := makeFlavor(t, t.TempDir(), "_forever_")
	sv := filepath.Join(flavor, "WTF", "Account", "ACCOUNT1", "SavedVariables")
	if err := os.MkdirAll(sv, 0o755); err != nil {
		t.Fatal(err)
	}
	other := strings.Replace(strings.Replace(wseExport, `"Seb"`, `"Anna"`, 1), `"realm":"Living Flame",`, "", 1)
	wse := fmt.Sprintf(`WSEDB = { ["profiles"] = { ["Default"] = { ["savedCharacters"] = {
		{ ["name"] = "Seb-Living Flame", ["data"] = %s, ["timestamp"] = 200 },
		{ ["name"] = "Anna-Living Flame", ["data"] = %s, ["timestamp"] = 100 },
		{ ["name"] = "Broken", ["data"] = "not json", ["timestamp"] = 300 },
	} } } }`, luaString(wseExport), luaString(other))
	if err := os.WriteFile(filepath.Join(sv, "WowSimsExporter.lua"), []byte(wse), 0o644); err != nil {
		t.Fatal(err)
	}
	mj := `MonsterJamBiSDB = {
		["entries"] = {
			["SebLivingFlame#Affliction"] = { ["owner"] = "Seb-LivingFlame", ["class"] = "Warlock", ["spec"] = "Affliction", ["label"] = "P1", ["ts"] = 50,
				["items"] = { [16] = { ["id"] = 17103, ["enchant"] = 2504, ["suffix"] = 0 }, [1] = { ["id"] = 16929, ["enchant"] = 0, ["suffix"] = 0 } } },
			["Bo-LivingFlame#Fire"] = { ["owner"] = "Bo-LivingFlame", ["class"] = "Mage", ["spec"] = "Fire", ["ts"] = 60, ["items"] = { [1] = { ["id"] = 1, ["enchant"] = 0, ["suffix"] = 0 } } },
			["Gone-LivingFlame#Arms"] = { ["owner"] = "Gone-LivingFlame", ["class"] = "Warrior", ["spec"] = "Arms", ["ts"] = 70, ["deleted"] = true, ["items"] = {} },
		},
		["processedInbox"] = { ["old-1"] = true },
	}`
	if err := os.WriteFile(filepath.Join(sv, addonName+".lua"), []byte(mj), 0o644); err != nil {
		t.Fatal(err)
	}
	return flavor
}

func TestReadGame(t *testing.T) {
	gd := ReadGame(makeGame(t))
	if len(gd.Accounts) != 1 || gd.Accounts[0] != "ACCOUNT1" {
		t.Fatalf("accounts %v", gd.Accounts)
	}
	if len(gd.Characters) != 2 {
		t.Fatalf("characters %+v", gd.Characters)
	}
	if gd.Characters[1].Key != "Anna-LivingFlame" {
		t.Fatalf("a missing realm comes from the entry name: %+v", gd.Characters[1])
	}
	seb := gd.Characters[0]
	if seb.Key != "Seb-LivingFlame" || seb.Page != "warlock/dps" || seb.Level != 60 || seb.Updated != 200 || len(seb.Gear) != 2 || seb.Export != wseExport {
		t.Fatalf("seb %+v", seb)
	}
	if len(gd.Guild) != 2 || gd.Guild[0].Owner != "Bo-LivingFlame" || gd.Guild[1].Name != "Seb" {
		t.Fatalf("guild %+v", gd.Guild)
	}
	aff := gd.Guild[1]
	if len(aff.Items) != 2 || aff.Items[0].Slot != 1 || aff.Items[1].Slot != 16 || aff.Items[1].Enchant != 2504 || aff.Label != "P1" {
		t.Fatalf("items %+v", aff.Items)
	}
	if !gd.Processed["old-1"] {
		t.Fatal("processed inbox ids")
	}
	if LastWrite(makeGame(t)).IsZero() {
		t.Fatal("LastWrite")
	}
}

func TestBuildItemIndex(t *testing.T) {
	db := `{"items":[
		{"id":1,"name":"Boss Sword","icon":"inv_sword_1","quality":4,"sources":[{"drop":{"npcId":10,"zoneId":20}}]},
		{"id":2,"name":"Trash Ring","icon":"r","quality":3,"sources":[{"drop":{"zoneId":20,"otherName":"Trash"}}]},
		{"id":3,"name":"Robe","icon":"x","quality":3,"sources":[{"crafted":{"profession":11,"spellId":1}}]},
		{"id":4,"name":"Quest Hat","icon":"x","quality":2,"sources":[{"quest":{"id":1,"name":"A Hat"}}]},
		{"id":5,"name":"Badge","icon":"x","quality":4,"sources":[{"pvp":{}}]},
		{"id":6,"name":"Rep Cloak","icon":"x","quality":3,"sources":[{"rep":{"repFactionId":59}}]},
		{"id":7,"name":"Plain","icon":"x","quality":1}
	],"zones":[{"id":20,"name":"Molten Core"}],"npcs":[{"id":10,"name":"Ragnaros"}],"factions":[{"id":59,"name":"Thorium Brotherhood"}]}`
	idx, err := BuildItemIndex([]byte(db))
	if err != nil {
		t.Fatal(err)
	}
	want := map[int]string{1: "Ragnaros in Molten Core", 2: "Drops in Molten Core", 3: "Crafted (Tailoring)", 4: "Quest: A Hat", 5: "PvP", 6: "Reputation: Thorium Brotherhood", 7: ""}
	for id, src := range want {
		if idx[id].Source != src {
			t.Errorf("item %d source %q, want %q", id, idx[id].Source, src)
		}
	}
	if idx[1].Name != "Boss Sword" || idx[1].Icon != "inv_sword_1" || idx[1].Quality != 4 {
		t.Fatalf("item 1 %+v", idx[1])
	}
}

func zipOf(t *testing.T, files map[string]string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(body))
	}
	_ = zw.Close()
	return buf.Bytes()
}

func TestUnzipRefusesEscapes(t *testing.T) {
	if _, err := unzipTo(zipOf(t, map[string]string{"../evil.txt": "x"}), t.TempDir(), 0); err == nil {
		t.Fatal("an entry outside the folder should fail")
	}
}

func TestInstallAddonZip(t *testing.T) {
	addons := t.TempDir()
	// The usual layout: the addon's folder at the top.
	data := zipOf(t, map[string]string{"WowSimsExporter/WowSimsExporter.toc": "## Version: 2.9\n", "WowSimsExporter/Libs/x.lua": "x"})
	if err := installAddonZip(data, addons, wseAddon); err != nil {
		t.Fatal(err)
	}
	if ok, v := tocVersion(filepath.Join(addons, wseAddon), wseAddon); !ok || v != "2.9" {
		t.Fatalf("toc %v %q", ok, v)
	}
	// Files at the top get a folder of their own.
	addons2 := t.TempDir()
	if err := installAddonZip(zipOf(t, map[string]string{"WowSimsExporter.toc": "## Version: 3\n"}), addons2, wseAddon); err != nil {
		t.Fatal(err)
	}
	if ok, _ := tocVersion(filepath.Join(addons2, wseAddon), wseAddon); !ok {
		t.Fatal("flat zip not installed")
	}
}

// fakeGitHub serves a release API and its assets.
func fakeGitHub(t *testing.T, releases map[string]string, assets map[string][]byte) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/repos/") {
			repo := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/repos/"), "/releases/latest")
			tag, ok := releases[repo]
			if !ok {
				http.NotFound(w, r)
				return
			}
			var list []map[string]any
			for name, body := range assets {
				list = append(list, map[string]any{"name": name, "size": len(body), "browser_download_url": "http://" + r.Host + "/dl/" + name})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": tag, "assets": list})
			return
		}
		if name, ok := strings.CutPrefix(r.URL.Path, "/dl/"); ok {
			_, _ = w.Write(assets[name])
			return
		}
		http.NotFound(w, r)
	}))
	old := githubAPI
	githubAPI = srv.URL
	t.Cleanup(func() { githubAPI = old; srv.Close() })
}

func TestInstallWSEAndEnsureAddons(t *testing.T) {
	fakeGitHub(t, map[string]string{wseRepo: "v2.9"}, map[string][]byte{
		"WowSimsExporter-v2.9-nolib.zip": zipOf(t, map[string]string{"bad": "x"}),
		"WowSimsExporter-v2.9.zip":       zipOf(t, map[string]string{"WowSimsExporter/WowSimsExporter.toc": "## Version: v2.9\n"}),
	})
	flavor := makeFlavor(t, t.TempDir(), "_forever_")
	notes := EnsureAddons(bundleFS(t), flavor)
	if len(notes) != 2 {
		t.Fatalf("notes %v", notes)
	}
	st := AddonStatuses(flavor)
	if !st[0].Installed || st[0].Version != bundledVersion(bundleFS(t)) || !st[1].Installed || st[1].Version != "v2.9" {
		t.Fatalf("status %+v", st)
	}
	if notes := EnsureAddons(bundleFS(t), flavor); len(notes) != 0 {
		t.Fatalf("a second run should change nothing: %v", notes)
	}
}

func TestEngineInstall(t *testing.T) {
	exe := "wowsimforever"
	if strings.HasSuffix(NewEngine("").exePath(), ".exe") {
		exe += ".exe"
	}
	fakeGitHub(t, map[string]string{engineRepo: "mj-sim-7"}, map[string][]byte{engineAsset: zipOf(t, map[string]string{exe: "binary"})})
	e := NewEngine(t.TempDir())
	rel, err := latestRelease(engineRepo)
	if err != nil {
		t.Fatal(err)
	}
	a := rel.asset(func(n string) bool { return n == engineAsset })
	if a == nil {
		t.Fatal("no asset")
	}
	if err := e.install(a.URL, rel.Tag); err != nil {
		t.Fatal(err)
	}
	if e.installedVersion() != "mj-sim-7" || e.Status().Version != "mj-sim-7" {
		t.Fatalf("version %q", e.installedVersion())
	}
}

func testApp(t *testing.T, flavor string) (*App, func(method, path string, body any) (int, map[string]any)) {
	app := &App{
		configPath: filepath.Join(t.TempDir(), "config.json"), dataDir: t.TempDir(), token: "secret",
		addon: bundleFS(t), engine: NewEngine(t.TempDir()), quit: make(chan struct{}), lastPing: time.Now(),
	}
	app.updater = NewUpdater(app.dataDir)
	app.cfg.FlavorPath = flavor
	srv := httptest.NewServer(app.routes())
	t.Cleanup(srv.Close)
	do := func(method, path string, body any) (int, map[string]any) {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req, _ := http.NewRequest(method, srv.URL+path, &buf)
		req.Header.Set("X-Token", "secret")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}
	return app, do
}

func TestServerFlow(t *testing.T) {
	flavor := makeGame(t)
	_, do := testApp(t, flavor)

	code, st := do("GET", "/api/state", nil)
	if code != 200 || len(st["characters"].([]any)) != 2 || len(st["guild"].([]any)) != 2 {
		t.Fatalf("state %d %v", code, st)
	}
	if mine := st["mine"].([]any); len(mine) != 1 || mine[0].(map[string]any)["spec"] != "Affliction" {
		t.Fatalf("mine %v", st["mine"])
	}

	code, ch := do("GET", "/api/character?key=Seb-LivingFlame", nil)
	if code != 200 || ch["export"] != wseExport {
		t.Fatalf("character %d %v", code, ch)
	}
	if code, _ := do("GET", "/api/character?key=Nobody-X", nil); code != 404 {
		t.Fatalf("missing character: %d", code)
	}

	// Saving installs the addon when needed and queues the list for that character.
	bis := "MJBIS1;Warlock;Affliction;1:16929:0:0;16:17103:2504:0"
	if code, out := do("POST", "/api/bis", map[string]string{"key": "Seb-LivingFlame", "label": "Naxx", "bis": bis}); code != 200 || out["char"] != "Seb" {
		t.Fatalf("bis %d %v", code, out)
	}
	// A second save for the same spec replaces the waiting one.
	if code, _ := do("POST", "/api/bis", map[string]string{"key": "Seb-LivingFlame", "label": "Naxx v2", "bis": bis}); code != 200 {
		t.Fatal("second save")
	}
	_, st = do("GET", "/api/state", nil)
	var pending []map[string]any
	for _, m := range st["mine"].([]any) {
		if mm := m.(map[string]any); mm["pending"] == true {
			pending = append(pending, mm)
		}
	}
	if len(pending) != 1 || pending[0]["label"] != "Naxx v2" || pending[0]["owner"] != "Seb-LivingFlame" || len(pending[0]["items"].([]any)) != 2 {
		t.Fatalf("pending %v", pending)
	}
	if code, _ := do("POST", "/api/inbox/remove", map[string]string{"id": pending[0]["inboxId"].(string)}); code != 200 {
		t.Fatal("remove")
	}
	// The Warlock page names its spec after the class; the list takes the character's spec.
	if code, out := do("POST", "/api/bis", map[string]string{"key": "Seb-LivingFlame", "bis": "MJBIS1;Warlock;Warlock;1:16929:0:0"}); code != 200 || out["spec"] != "Affliction" || !strings.Contains(out["bis"].(string), ";Affliction;") {
		t.Fatalf("shared page %d %v", code, out)
	}
	if code, out := do("POST", "/api/bis", map[string]string{"key": "Seb-LivingFlame", "bis": "junk"}); code != 400 || out["error"] == nil {
		t.Fatalf("junk %d %v", code, out)
	}

	if code, out := do("POST", "/api/items", map[string]any{"ids": []int{1, 2}}); code != 200 || len(out) != 0 {
		t.Fatalf("items before the engine loads: %d %v", code, out)
	}
}

func TestServerSettingsAndToken(t *testing.T) {
	root := t.TempDir()
	forever := makeFlavor(t, root, "_forever_")
	app, do := testApp(t, "")
	code, st := do("GET", "/api/state", nil)
	if code != 200 || st["flavorPath"] != "" {
		t.Fatalf("empty state %d %v", code, st)
	}
	if code, out := do("POST", "/api/settings", map[string]string{"flavorPath": root}); code != 200 || out["flavorPath"] != forever {
		t.Fatalf("settings %d %v", code, out)
	}
	if code, _ := do("POST", "/api/settings", map[string]string{"flavorPath": filepath.Join(root, "nope")}); code != 400 {
		t.Fatal("a missing folder should fail")
	}
	app2 := &App{configPath: app.configPath}
	app2.load()
	if app2.cfg.FlavorPath != forever {
		t.Fatalf("saved %q", app2.cfg.FlavorPath)
	}
	req, _ := http.NewRequest("GET", "http://"+strings.TrimPrefix(httptest.NewServer(app.routes()).URL, "http://")+"/api/state", nil)
	res, _ := http.DefaultClient.Do(req)
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("no token: %d", res.StatusCode)
	}
}
