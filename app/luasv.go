package main

import (
	"fmt"
	"strconv"
	"strings"
)

// A reader for the SavedVariables files the game writes: assignments of Lua tables made of
// strings, numbers, booleans and nested tables. Nothing here runs Lua.

// LuaTable keeps array and keyed parts apart, as Lua does. Keys are strings or numbers
// written as strings ("16").
type LuaTable struct {
	Array []any
	Map   map[string]any
}

func (t *LuaTable) Get(key string) any {
	if t == nil {
		return nil
	}
	if v, ok := t.Map[key]; ok {
		return v
	}
	if i, err := strconv.Atoi(key); err == nil && i >= 1 && i <= len(t.Array) {
		return t.Array[i-1]
	}
	return nil
}

func (t *LuaTable) Table(key string) *LuaTable {
	v, _ := t.Get(key).(*LuaTable)
	return v
}

func (t *LuaTable) String(key string) string {
	v, _ := t.Get(key).(string)
	return v
}

func (t *LuaTable) Number(key string) float64 {
	v, _ := t.Get(key).(float64)
	return v
}

func (t *LuaTable) Bool(key string) bool {
	v, _ := t.Get(key).(bool)
	return v
}

// Items is the array part followed by the numeric keys, in key order, for tables the game
// wrote with explicit indexes.
func (t *LuaTable) Items() []any {
	if t == nil {
		return nil
	}
	return t.Array
}

type luaParser struct {
	src string
	pos int
}

func (p *luaParser) errorf(format string, args ...any) error {
	line := 1 + strings.Count(p.src[:p.pos], "\n")
	return fmt.Errorf("SavedVariables line %d: %s", line, fmt.Sprintf(format, args...))
}

func (p *luaParser) skip() {
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			p.pos++
		case strings.HasPrefix(p.src[p.pos:], "--[["):
			end := strings.Index(p.src[p.pos+4:], "]]")
			if end < 0 {
				p.pos = len(p.src)
			} else {
				p.pos += 4 + end + 2
			}
		case strings.HasPrefix(p.src[p.pos:], "--"):
			end := strings.IndexByte(p.src[p.pos:], '\n')
			if end < 0 {
				p.pos = len(p.src)
			} else {
				p.pos += end + 1
			}
		default:
			return
		}
	}
}

func (p *luaParser) peek() byte {
	p.skip()
	if p.pos >= len(p.src) {
		return 0
	}
	return p.src[p.pos]
}

func isIdentStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isIdent(c byte) bool {
	return isIdentStart(c) || (c >= '0' && c <= '9')
}

func (p *luaParser) ident() string {
	p.skip()
	start := p.pos
	for p.pos < len(p.src) && isIdent(p.src[p.pos]) {
		p.pos++
	}
	return p.src[start:p.pos]
}

func (p *luaParser) str() (string, error) {
	quote := p.src[p.pos]
	p.pos++
	var b strings.Builder
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		if c == quote {
			p.pos++
			return b.String(), nil
		}
		if c == '\\' && p.pos+1 < len(p.src) {
			p.pos++
			e := p.src[p.pos]
			switch e {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			case 'a':
				b.WriteByte('\a')
			case 'b':
				b.WriteByte('\b')
			case 'f':
				b.WriteByte('\f')
			case 'v':
				b.WriteByte('\v')
			case '\n':
				b.WriteByte('\n')
			default:
				if e >= '0' && e <= '9' {
					n := 0
					for i := 0; i < 3 && p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9'; i++ {
						n = n*10 + int(p.src[p.pos]-'0')
						p.pos++
					}
					p.pos--
					b.WriteByte(byte(n))
				} else {
					b.WriteByte(e)
				}
			}
			p.pos++
			continue
		}
		b.WriteByte(c)
		p.pos++
	}
	return "", p.errorf("unterminated string")
}

func (p *luaParser) number() (float64, error) {
	start := p.pos
	if p.src[p.pos] == '-' {
		p.pos++
	}
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		if (c >= '0' && c <= '9') || c == '.' || c == 'e' || c == 'E' || c == 'x' || c == 'X' ||
			(c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F') ||
			((c == '+' || c == '-') && (p.src[p.pos-1] == 'e' || p.src[p.pos-1] == 'E')) {
			p.pos++
			continue
		}
		break
	}
	text := p.src[start:p.pos]
	if strings.HasPrefix(strings.TrimPrefix(text, "-"), "0x") || strings.HasPrefix(strings.TrimPrefix(text, "-"), "0X") {
		n, err := strconv.ParseInt(text, 0, 64)
		return float64(n), err
	}
	switch text {
	case "inf", "-inf":
		return 0, nil
	}
	n, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0, p.errorf("bad number %q", text)
	}
	return n, nil
}

func keyString(v any) string {
	switch k := v.(type) {
	case string:
		return k
	case float64:
		if k == float64(int64(k)) {
			return strconv.FormatInt(int64(k), 10)
		}
		return strconv.FormatFloat(k, 'g', -1, 64)
	case bool:
		return strconv.FormatBool(k)
	}
	return fmt.Sprint(v)
}

func (p *luaParser) table() (*LuaTable, error) {
	p.pos++ // {
	t := &LuaTable{Map: map[string]any{}}
	for {
		c := p.peek()
		if c == '}' {
			p.pos++
			// Numeric keys that continue the array part go into it, as Lua would.
			for {
				k := strconv.Itoa(len(t.Array) + 1)
				v, ok := t.Map[k]
				if !ok {
					break
				}
				t.Array = append(t.Array, v)
				delete(t.Map, k)
			}
			return t, nil
		}
		if c == 0 {
			return nil, p.errorf("unterminated table")
		}
		var key any
		hasKey := false
		if c == '[' {
			p.pos++
			k, err := p.value()
			if err != nil {
				return nil, err
			}
			if p.peek() != ']' {
				return nil, p.errorf("expected ]")
			}
			p.pos++
			if p.peek() != '=' {
				return nil, p.errorf("expected =")
			}
			p.pos++
			key, hasKey = k, true
		} else if isIdentStart(c) {
			save := p.pos
			name := p.ident()
			if p.peek() == '=' && name != "true" && name != "false" && name != "nil" {
				p.pos++
				key, hasKey = name, true
			} else {
				p.pos = save
			}
		}
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		if hasKey {
			if v != nil {
				t.Map[keyString(key)] = v
			}
		} else {
			t.Array = append(t.Array, v)
		}
		if c := p.peek(); c == ',' || c == ';' {
			p.pos++
		}
	}
}

func (p *luaParser) value() (any, error) {
	c := p.peek()
	switch {
	case c == '{':
		return p.table()
	case c == '"' || c == '\'':
		return p.str()
	case c == '-' || c == '.' || (c >= '0' && c <= '9'):
		return p.number()
	case isIdentStart(c):
		switch name := p.ident(); name {
		case "true":
			return true, nil
		case "false":
			return false, nil
		case "nil":
			return nil, nil
		default:
			return nil, p.errorf("unexpected %q", name)
		}
	case c == 0:
		return nil, p.errorf("unexpected end of file")
	}
	return nil, p.errorf("unexpected %q", string(c))
}

// ParseSavedVariables returns the global assignments in a SavedVariables file.
func ParseSavedVariables(src string) (map[string]any, error) {
	src = strings.TrimPrefix(src, "\ufeff")
	p := &luaParser{src: src}
	out := map[string]any{}
	for {
		if p.peek() == 0 {
			return out, nil
		}
		name := p.ident()
		if name == "" {
			return nil, p.errorf("expected a variable name")
		}
		if p.peek() != '=' {
			return nil, p.errorf("expected = after %s", name)
		}
		p.pos++
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		out[name] = v
	}
}
