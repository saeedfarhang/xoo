package export

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const maxSegmentRunes = 80

func NoteFileName(title string) string {
	return SafeSegment(title, "Untitled") + ".md"
}

func ZipFileName(title string) string {
	return SafeSegment(title, "Workspace") + ".zip"
}

func DirName(title string) string {
	return SafeSegment(title, "Workspace")
}

func SafeSegment(name, fallback string) string {
	name = strings.TrimSpace(name)
	var b strings.Builder
	b.Grow(len(name))
	for _, r := range name {
		switch {
		case r < 32 || r == 127:
			continue
		case r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' ||
			r == '"' || r == '<' || r == '>' || r == '|':
			b.WriteByte('-')
		default:
			b.WriteRune(r)
		}
	}
	s := strings.Trim(b.String(), " .")
	if s == "" || s == "." || s == ".." {
		return fallback
	}
	if utf8.RuneCountInString(s) > maxSegmentRunes {
		runes := []rune(s)
		s = strings.Trim(string(runes[:maxSegmentRunes]), " .")
		if s == "" {
			return fallback
		}
	}
	upper := strings.ToUpper(s)
	switch upper {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return "_" + s
	}
	return s
}

func Unique(used map[string]struct{}, name string) string {
	key := strings.ToLower(name)
	if _, ok := used[key]; !ok {
		used[key] = struct{}{}
		return name
	}
	ext := ""
	base := name
	if i := strings.LastIndex(name, "."); i > 0 && !strings.Contains(name[i+1:], " ") {
		ext = name[i:]
		base = name[:i]
	}
	for n := 2; n < 10000; n++ {
		cand := fmt.Sprintf("%s %d%s", base, n, ext)
		k := strings.ToLower(cand)
		if _, ok := used[k]; !ok {
			used[k] = struct{}{}
			return cand
		}
	}
	return name
}

func ContentDisposition(filename string) string {
	ascii := asciiFilename(filename)
	return fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, ascii, rfc5987(filename))
}

func asciiFilename(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r >= 0x20 && r <= 0x7e && r != '"' && r != '\\' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	s := strings.Trim(b.String(), " .")
	if s == "" {
		return "download"
	}
	return s
}

func rfc5987(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '.' || c == '_' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
