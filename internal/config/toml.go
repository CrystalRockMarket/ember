package config

// A deliberately small TOML-subset parser so Ember has zero third-party
// dependencies (easier to audit, easier to get into Debian/Ubuntu).
//
// Supported: comments (#), [section], key = "string" | 'string' | int |
// float | true/false | ["array", "of", "strings"]. That is all Ember's
// config needs.

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type table map[string]map[string]any

func parseTOML(text string) (table, error) {
	t := table{"": {}}
	section := ""
	sc := bufio.NewScanner(strings.NewReader(text))
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	ln := 0
	for sc.Scan() {
		ln++
		line := strings.TrimSpace(stripComment(sc.Text()))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.TrimSpace(line[1 : len(line)-1])
			if _, ok := t[section]; !ok {
				t[section] = map[string]any{}
			}
			continue
		}
		eq := strings.Index(line, "=")
		if eq < 0 {
			return nil, fmt.Errorf("line %d: expected key = value", ln)
		}
		key := strings.TrimSpace(line[:eq])
		raw := strings.TrimSpace(line[eq+1:])
		v, err := parseValue(raw)
		if err != nil {
			return nil, fmt.Errorf("line %d (%s): %v", ln, key, err)
		}
		t[section][key] = v
	}
	return t, sc.Err()
}

func stripComment(s string) string {
	inS, inD := false, false
	for i, r := range s {
		switch r {
		case '\'':
			if !inD {
				inS = !inS
			}
		case '"':
			if !inS && (i == 0 || s[i-1] != '\\') {
				inD = !inD
			}
		case '#':
			if !inS && !inD {
				return s[:i]
			}
		}
	}
	return s
}

func parseValue(raw string) (any, error) {
	switch {
	case raw == "true":
		return true, nil
	case raw == "false":
		return false, nil
	case strings.HasPrefix(raw, "\""):
		return strconv.Unquote(raw)
	case strings.HasPrefix(raw, "'") && strings.HasSuffix(raw, "'") && len(raw) >= 2:
		return raw[1 : len(raw)-1], nil
	case strings.HasPrefix(raw, "["):
		if !strings.HasSuffix(raw, "]") {
			return nil, fmt.Errorf("arrays must be on one line")
		}
		inner := strings.TrimSpace(raw[1 : len(raw)-1])
		out := []string{}
		if inner == "" {
			return out, nil
		}
		for _, part := range splitArray(inner) {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			v, err := parseValue(part)
			if err != nil {
				return nil, err
			}
			out = append(out, fmt.Sprint(v))
		}
		return out, nil
	}
	if i, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return i, nil
	}
	if f, err := strconv.ParseFloat(raw, 64); err == nil {
		return f, nil
	}
	return nil, fmt.Errorf("cannot parse value %q (strings need quotes)", raw)
}

func splitArray(s string) []string {
	var parts []string
	inS, inD, start := false, false, 0
	for i, r := range s {
		switch r {
		case '\'':
			if !inD {
				inS = !inS
			}
		case '"':
			if !inS {
				inD = !inD
			}
		case ',':
			if !inS && !inD {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	return append(parts, s[start:])
}

// SetValue edits one key in a TOML file in place, keeping comments and
// layout. raw must already be a TOML literal (e.g. `"admin"` or `true`).
func SetValue(path, section, key, raw string) error {
	if _, err := parseValue(raw); err != nil {
		return err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := strings.Split(string(b), "\n")
	cur := ""
	secEnd := -1
	for i, l := range lines {
		tl := strings.TrimSpace(l)
		if strings.HasPrefix(tl, "[") && strings.HasSuffix(tl, "]") {
			if cur == section && secEnd < 0 {
				secEnd = i
			}
			cur = strings.TrimSpace(tl[1 : len(tl)-1])
			continue
		}
		if cur != section {
			continue
		}
		code := strings.TrimSpace(stripComment(l))
		if eq := strings.Index(code, "="); eq > 0 && strings.TrimSpace(code[:eq]) == key {
			comment := ""
			if c := l[len(stripComment(l)):]; c != "" {
				comment = "  " + strings.TrimSpace(c)
			}
			lines[i] = key + " = " + raw + comment
			return writeAtomic(path, strings.Join(lines, "\n"))
		}
	}
	newLine := key + " = " + raw
	switch {
	case cur == section && secEnd < 0: // section is last in file
		lines = append(lines, newLine)
	case secEnd >= 0:
		lines = append(lines[:secEnd], append([]string{newLine, ""}, lines[secEnd:]...)...)
	default:
		lines = append(lines, "", "["+section+"]", newLine)
	}
	return writeAtomic(path, strings.Join(lines, "\n"))
}

func writeAtomic(path, content string) error {
	st, err := os.Stat(path)
	mode := os.FileMode(0o644)
	if err == nil {
		mode = st.Mode().Perm()
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), mode); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
