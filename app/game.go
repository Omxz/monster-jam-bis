package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Reading what the game saved: characters from the WoWSims Exporter addon (gear, talents and
// spec, saved whenever they change) and the guild's lists from the MonsterJamBiS addon.
// The game writes SavedVariables when a character logs out or reloads its UI.

const wseAddon = "WowSimsExporter"

type Character struct {
	Key     string `json:"key"` // Name-Realm, the realm without spaces, as the BiS addon writes owners
	Name    string `json:"name"`
	Realm   string `json:"realm"`
	Class   string `json:"class"` // lower case, e.g. "warlock"
	Race    string `json:"race"`
	Level   int    `json:"level"`
	Spec    string `json:"spec"` // as the exporter names it, e.g. "affliction"
	Page    string `json:"page"` // the sim page, e.g. "warlock/dps"
	Updated int64  `json:"updated"`
	Account string `json:"account"`
	Gear    []int  `json:"gear"` // item ids, for the preview
	Export  string `json:"-"`    // the exporter's JSON, which the sim imports
}

type ListItem struct {
	Slot    int `json:"slot"`
	ID      int `json:"id"`
	Enchant int `json:"enchant"`
	Suffix  int `json:"suffix"`
}

type GuildList struct {
	Owner   string     `json:"owner"`
	Name    string     `json:"name"`
	Class   string     `json:"class"`
	Spec    string     `json:"spec"`
	Label   string     `json:"label"`
	Updated int64      `json:"updated"`
	Items   []ListItem `json:"items"`
}

type GameData struct {
	Accounts   []string        `json:"accounts"`
	Characters []Character     `json:"characters"`
	Guild      []GuildList     `json:"guild"`
	Processed  map[string]bool `json:"-"` // inbox ids the addon has imported
	Problems   []string        `json:"problems,omitempty"`
}

func normalizeRealm(r string) string {
	return strings.NewReplacer(" ", "", "-", "", "'", "").Replace(r)
}

func accountDirs(flavorPath string) []string {
	matches, _ := filepath.Glob(filepath.Join(flavorPath, "WTF", "Account", "*", "SavedVariables"))
	sort.Strings(matches)
	return matches
}

func readSV(path string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseSavedVariables(string(data))
}

// The sim's pages, from the exporter's Forever flavor.
var simPages = map[string]bool{
	"druid/balance": true, "druid/feralbear": true, "druid/feralcat": true, "druid/restoration": true,
	"hunter/dps": true, "mage/dps": true, "paladin/holy": true, "paladin/protection": true,
	"paladin/retribution": true, "priest/dps": true, "priest/healer": true, "rogue/dps": true,
	"shaman/elemental": true, "shaman/enhancement": true, "shaman/restoration": true,
	"warlock/dps": true, "warrior/dps": true, "warrior/protection": true,
}

var specRoles = map[string]string{
	"protection": "tank", "feral_bear": "tank", "guardian": "tank", "tank": "tank",
	"restoration": "healer", "holy": "healer", "disc": "healer", "holy_disc": "healer",
}

func SimPage(class, spec string) string {
	class = strings.ToLower(class)
	simSpec := map[string]string{"feral": "feralcat", "feral_bear": "feralbear", "guardian": "feralbear"}[spec]
	if simSpec == "" {
		simSpec = spec
	}
	candidates := []string{class + "/" + simSpec}
	switch specRoles[spec] {
	case "tank":
		candidates = append(candidates, class+"/protection")
	case "healer":
		candidates = append(candidates, class+"/healer")
	}
	candidates = append(candidates, class+"/dps")
	for _, c := range candidates {
		if simPages[c] {
			return c
		}
	}
	return ""
}

func asInt(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case string:
		i, _ := strconv.Atoi(n)
		return i
	}
	return 0
}

func characterFromExport(account, data string, saved int64, entryName string) (Character, bool) {
	var j struct {
		Name   string `json:"name"`
		Realm  string `json:"realm"`
		Class  string `json:"class"`
		Race   string `json:"race"`
		Level  int    `json:"level"`
		Spec   string `json:"spec"`
		Flavor string `json:"flavor"`
		Gear   struct {
			Items []json.RawMessage `json:"items"`
		} `json:"gear"`
	}
	if err := json.Unmarshal([]byte(data), &j); err != nil || j.Name == "" || j.Class == "" {
		return Character{}, false
	}
	// The exporter can leave the realm out for your own character; its entry's name has it.
	if j.Realm == "" {
		if _, realm, ok := strings.Cut(entryName, "-"); ok {
			j.Realm = realm
		}
	}
	c := Character{
		Key: j.Name + "-" + normalizeRealm(j.Realm), Name: j.Name, Realm: j.Realm, Class: strings.ToLower(j.Class),
		Race: j.Race, Level: j.Level, Spec: j.Spec, Page: SimPage(j.Class, j.Spec), Updated: saved,
		Account: account, Export: data,
	}
	for _, raw := range j.Gear.Items {
		var it struct {
			ID int `json:"id"`
		}
		if json.Unmarshal(raw, &it) == nil && it.ID > 0 {
			c.Gear = append(c.Gear, it.ID)
		}
	}
	return c, true
}

// wseCharacters walks WSEDB.profiles.*.savedCharacters.
func wseCharacters(account string, sv map[string]any) []Character {
	db, _ := sv["WSEDB"].(*LuaTable)
	profiles := db.Table("profiles")
	if profiles == nil {
		return nil
	}
	var out []Character
	visit := func(p *LuaTable) {
		saved := p.Table("savedCharacters")
		if saved == nil {
			return
		}
		entries := append([]any{}, saved.Array...)
		for _, v := range saved.Map {
			entries = append(entries, v)
		}
		for _, e := range entries {
			t, ok := e.(*LuaTable)
			if !ok {
				continue
			}
			if c, ok := characterFromExport(account, t.String("data"), int64(t.Number("timestamp")), t.String("name")); ok {
				out = append(out, c)
			}
		}
	}
	for _, p := range profiles.Map {
		if t, ok := p.(*LuaTable); ok {
			visit(t)
		}
	}
	return out
}

func guildLists(sv map[string]any) []GuildList {
	db, _ := sv["MonsterJamBiSDB"].(*LuaTable)
	entries := db.Table("entries")
	if entries == nil {
		return nil
	}
	var out []GuildList
	for _, v := range entries.Map {
		e, ok := v.(*LuaTable)
		if !ok || e.Bool("deleted") || e.String("owner") == "" {
			continue
		}
		g := GuildList{
			Owner: e.String("owner"), Class: e.String("class"), Spec: e.String("spec"),
			Label: e.String("label"), Updated: int64(e.Number("ts")),
		}
		g.Name = strings.SplitN(g.Owner, "-", 2)[0]
		if items := e.Table("items"); items != nil {
			add := func(slot int, it *LuaTable) {
				if it == nil || asInt(it.Get("id")) == 0 {
					return
				}
				g.Items = append(g.Items, ListItem{Slot: slot, ID: asInt(it.Get("id")), Enchant: asInt(it.Get("enchant")), Suffix: asInt(it.Get("suffix"))})
			}
			for i, it := range items.Array {
				t, _ := it.(*LuaTable)
				add(i+1, t)
			}
			for k, it := range items.Map {
				t, _ := it.(*LuaTable)
				add(asInt(k), t)
			}
		}
		sort.Slice(g.Items, func(i, j int) bool { return slotOrder(g.Items[i].Slot) < slotOrder(g.Items[j].Slot) })
		out = append(out, g)
	}
	return out
}

var slotOrderList = []int{1, 2, 3, 15, 5, 9, 10, 6, 7, 8, 11, 12, 13, 14, 16, 17, 18}

func slotOrder(slot int) int {
	for i, s := range slotOrderList {
		if s == slot {
			return i
		}
	}
	return 99
}

// ReadGame gathers characters and guild lists from every account under a client folder.
func ReadGame(flavorPath string) GameData {
	gd := GameData{Accounts: []string{}, Characters: []Character{}, Guild: []GuildList{}, Processed: map[string]bool{}}
	chars := map[string]Character{}
	guild := map[string]GuildList{}
	for _, dir := range accountDirs(flavorPath) {
		account := filepath.Base(filepath.Dir(dir))
		gd.Accounts = append(gd.Accounts, account)
		if sv, err := readSV(filepath.Join(dir, wseAddon+".lua")); err == nil {
			for _, c := range wseCharacters(account, sv) {
				if old, ok := chars[c.Key]; !ok || old.Updated < c.Updated {
					chars[c.Key] = c
				}
			}
		} else if !os.IsNotExist(err) {
			gd.Problems = append(gd.Problems, err.Error())
		}
		if sv, err := readSV(filepath.Join(dir, addonName+".lua")); err == nil {
			if db, ok := sv["MonsterJamBiSDB"].(*LuaTable); ok {
				if p := db.Table("processedInbox"); p != nil {
					for id := range p.Map {
						gd.Processed[id] = true
					}
				}
			}
			for _, g := range guildLists(sv) {
				k := g.Owner + "#" + g.Spec
				if old, ok := guild[k]; !ok || old.Updated < g.Updated {
					guild[k] = g
				}
			}
		} else if !os.IsNotExist(err) {
			gd.Problems = append(gd.Problems, err.Error())
		}
	}
	for _, c := range chars {
		gd.Characters = append(gd.Characters, c)
	}
	sort.Slice(gd.Characters, func(i, j int) bool { return gd.Characters[i].Updated > gd.Characters[j].Updated })
	for _, g := range guild {
		gd.Guild = append(gd.Guild, g)
	}
	sort.Slice(gd.Guild, func(i, j int) bool {
		if gd.Guild[i].Owner != gd.Guild[j].Owner {
			return gd.Guild[i].Owner < gd.Guild[j].Owner
		}
		return gd.Guild[i].Spec < gd.Guild[j].Spec
	})
	return gd
}

// LastWrite is the newest change time of the files ReadGame reads, so the app can notice a logout.
func LastWrite(flavorPath string) time.Time {
	var newest time.Time
	for _, dir := range accountDirs(flavorPath) {
		for _, f := range []string{wseAddon + ".lua", addonName + ".lua"} {
			if st, err := os.Stat(filepath.Join(dir, f)); err == nil && st.ModTime().After(newest) {
				newest = st.ModTime()
			}
		}
	}
	return newest
}
