package main

import (
	"fmt"
	"strconv"
	"strings"
)

// The same rules as the addon's Codec.lua ParseBis, so the app can reject a bad paste
// before it reaches the game.

const bisPrefix = "MJBIS1"

var slotNames = map[int]string{
	1: "Head", 2: "Neck", 3: "Shoulder", 5: "Chest", 6: "Waist", 7: "Legs", 8: "Feet",
	9: "Wrist", 10: "Hands", 11: "Finger 1", 12: "Finger 2", 13: "Trinket 1", 14: "Trinket 2",
	15: "Back", 16: "Main Hand", 17: "Off Hand", 18: "Ranged",
}

type BisItem struct {
	Slot     int    `json:"slot"`
	SlotName string `json:"slotName"`
	ID       int    `json:"id"`
	Enchant  int    `json:"enchant"`
	Suffix   int    `json:"suffix"`
}

type BisList struct {
	Class string    `json:"class"`
	Spec  string    `json:"spec"`
	Items []BisItem `json:"items"`
}

func parseUint(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

func ParseBis(s string) (*BisList, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("empty string")
	}
	fields := strings.Split(s, ";")
	if fields[0] != bisPrefix {
		return nil, fmt.Errorf("not a Monster Jam BiS string (it must start with %s)", bisPrefix)
	}
	if len(fields) < 3 || strings.TrimSpace(fields[1]) == "" || strings.TrimSpace(fields[2]) == "" {
		return nil, fmt.Errorf("missing class or spec")
	}
	list := &BisList{Class: strings.TrimSpace(fields[1]), Spec: strings.TrimSpace(fields[2])}
	at := map[int]int{} // slot -> index in Items; a repeated slot keeps the last item, as the addon does
	for _, f := range fields[3:] {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		parts := strings.Split(f, ":")
		for len(parts) < 4 {
			parts = append(parts, "0")
		}
		slot, ok1 := parseUint(parts[0])
		id, ok2 := parseUint(parts[1])
		enchant, ok3 := parseUint(parts[2])
		suffix, ok4 := parseUint(parts[3])
		if !ok1 || !ok2 || !ok3 || !ok4 {
			return nil, fmt.Errorf("bad item field '%s'", f)
		}
		name, known := slotNames[slot]
		if !known {
			return nil, fmt.Errorf("unknown slot %d", slot)
		}
		if id == 0 {
			continue
		}
		item := BisItem{Slot: slot, SlotName: name, ID: id, Enchant: enchant, Suffix: suffix}
		if i, dup := at[slot]; dup {
			list.Items[i] = item
			continue
		}
		at[slot] = len(list.Items)
		list.Items = append(list.Items, item)
	}
	if len(list.Items) == 0 {
		return nil, fmt.Errorf("the string holds no items")
	}
	return list, nil
}

// Normalized writes the list back in the canonical form, which only holds characters
// that are safe inside a Lua string.
func (l *BisList) Normalized() string {
	clean := func(s string) string {
		return strings.TrimSpace(strings.Map(func(r rune) rune {
			switch r {
			case ';', ':', '|', '#', '=', ',', '"', '\\', '\n', '\r', '\t':
				return ' '
			}
			return r
		}, s))
	}
	parts := []string{bisPrefix, clean(l.Class), clean(l.Spec)}
	for _, it := range l.Items {
		parts = append(parts, fmt.Sprintf("%d:%d:%d:%d", it.Slot, it.ID, it.Enchant, it.Suffix))
	}
	return strings.Join(parts, ";")
}
