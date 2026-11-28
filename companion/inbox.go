package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The app hands lists to the addon through Inbox.lua, an addon file the game reads at every
// login and /reload. companion-inbox.json next to it is the app's own copy; the game ignores it.
const (
	inboxLua  = "Inbox.lua"
	inboxJSON = "companion-inbox.json"
	maxInbox  = 50
)

type InboxEntry struct {
	ID      string `json:"id"`
	Char    string `json:"char"`
	Label   string `json:"label"`
	Bis     string `json:"bis"`
	Class   string `json:"class"`
	Spec    string `json:"spec"`
	Items   int    `json:"items"`
	Created string `json:"created"`
}

func newID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%d-%s", time.Now().Unix(), hex.EncodeToString(b))
}

func ReadInbox(addonPath string) ([]InboxEntry, error) {
	data, err := os.ReadFile(filepath.Join(addonPath, inboxJSON))
	if errors.Is(err, fs.ErrNotExist) {
		return []InboxEntry{}, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []InboxEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("reading %s: %w", inboxJSON, err)
	}
	return entries, nil
}

// luaQuote writes s as a Lua string literal, escaping everything outside printable ASCII
// except UTF-8 bytes, which Lua strings carry as they are.
func luaQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"' || c == '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c < 0x20 || c == 0x7f:
			fmt.Fprintf(&b, "\\%03d", c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func InboxLua(entries []InboxEntry) string {
	var b strings.Builder
	b.WriteString("-- Written by the Monster Jam BiS companion app. Leave it in place; the app rewrites it.\n")
	b.WriteString("MonsterJamBiS_Inbox = { entries = {\n")
	for _, e := range entries {
		fmt.Fprintf(&b, "\t{ id = %s, char = %s, label = %s, bis = %s },\n",
			luaQuote(e.ID), luaQuote(e.Char), luaQuote(e.Label), luaQuote(e.Bis))
	}
	b.WriteString("} }\n")
	return b.String()
}

func writeAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func WriteInbox(addonPath string, entries []InboxEntry) error {
	if len(entries) > maxInbox {
		entries = entries[len(entries)-maxInbox:]
	}
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	if err := writeAtomic(filepath.Join(addonPath, inboxJSON), data); err != nil {
		return err
	}
	return writeAtomic(filepath.Join(addonPath, inboxLua), []byte(InboxLua(entries)))
}

func cleanText(s string, max int) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 0x20 || strings.ContainsRune(`;:|#=,"\`, r) {
			return ' '
		}
		return r
	}, s))
	if r := []rune(s); len(r) > max {
		s = string(r[:max])
	}
	return s
}

// AddToInbox validates a pasted string and queues it for the named character.
func AddToInbox(addonPath, char, label, bis string) (*InboxEntry, error) {
	char = cleanText(char, 64)
	if char == "" {
		return nil, fmt.Errorf("enter the character name the list is for")
	}
	list, err := ParseBis(bis)
	if err != nil {
		return nil, err
	}
	entries, err := ReadInbox(addonPath)
	if err != nil {
		return nil, err
	}
	e := InboxEntry{
		ID: newID(), Char: char, Label: cleanText(label, 40), Bis: list.Normalized(),
		Class: list.Class, Spec: list.Spec, Items: len(list.Items), Created: time.Now().Format("2006-01-02 15:04"),
	}
	entries = append(entries, e)
	if err := WriteInbox(addonPath, entries); err != nil {
		return nil, err
	}
	return &e, nil
}

func RemoveFromInbox(addonPath, id string) error {
	entries, err := ReadInbox(addonPath)
	if err != nil {
		return err
	}
	kept := entries[:0]
	for _, e := range entries {
		if e.ID != id {
			kept = append(kept, e)
		}
	}
	return WriteInbox(addonPath, kept)
}

// InstallAddon copies the addon bundled in the app into the client's AddOns folder, then
// rewrites Inbox.lua from the app's copy so queued lists survive an update.
func InstallAddon(bundle fs.FS, flavorPath string) (string, error) {
	dest := addonDir(flavorPath)
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return "", err
	}
	err := fs.WalkDir(bundle, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(bundle, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dest, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return writeAtomic(target, data)
	})
	if err != nil {
		return "", err
	}
	entries, err := ReadInbox(dest)
	if err != nil {
		return "", err
	}
	return dest, WriteInbox(dest, entries)
}
