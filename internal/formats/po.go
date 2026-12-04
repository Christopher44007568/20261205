package formats

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"i18nconv/internal/model"
)

// PO implements a gettext PO parser/serializer supporting msgctxt, plural
// forms, and all comment kinds (#, #., #:, #,).

type poState struct {
	entry     model.Entry
	plurals   map[int]string
	section   string // "", "msgid", "msgid_plural", "msgstr", "msgstr[N]"
	pluralIdx int
	hasAny    bool
}

func parsePO(content []byte) (*model.Resource, error) {
	res := &model.Resource{Format: PO}
	st := &poState{plurals: map[int]string{}}

	flush := func() {
		if !st.hasAny {
			return
		}
		if len(st.plurals) > 0 {
			st.entry.Plurals = st.plurals
			if v, ok := st.plurals[0]; ok {
				st.entry.Singular = v
			}
		}
		// Skip the PO header entry (empty msgid with metadata msgstr).
		if st.entry.ID == "" && st.entry.Context == "" {
			*st = poState{plurals: map[int]string{}}
			return
		}
		res.Entries = append(res.Entries, st.entry)
		*st = poState{plurals: map[int]string{}}
	}

	lines := strings.Split(string(content), "\n")
	for ln, raw := range lines {
		line := strings.TrimSpace(raw)
		switch {
		case line == "":
			flush()
		case strings.HasPrefix(line, "#."):
			st.entry.Extracted = append(st.entry.Extracted, strings.TrimSpace(line[2:]))
			st.hasAny = true
		case strings.HasPrefix(line, "#:"):
			st.entry.References = append(st.entry.References, strings.Fields(line[2:])...)
			st.hasAny = true
		case strings.HasPrefix(line, "#,"):
			st.entry.Flags = append(st.entry.Flags, splitCommaList(line[2:])...)
			st.hasAny = true
		case strings.HasPrefix(line, "#"):
			st.entry.Comments = append(st.entry.Comments, strings.TrimSpace(line[1:]))
			st.hasAny = true
		case strings.HasPrefix(line, "msgctxt"):
			s, err := poString(line[len("msgctxt"):])
			if err != nil {
				return nil, fmt.Errorf("po line %d: %w", ln+1, err)
			}
			st.entry.Context = s
			st.section = "msgctxt"
			st.hasAny = true
		case strings.HasPrefix(line, "msgid_plural"):
			s, err := poString(line[len("msgid_plural"):])
			if err != nil {
				return nil, fmt.Errorf("po line %d: %w", ln+1, err)
			}
			st.entry.PluralID = s
			st.section = "msgid_plural"
			st.hasAny = true
		case strings.HasPrefix(line, "msgid"):
			s, err := poString(line[len("msgid"):])
			if err != nil {
				return nil, fmt.Errorf("po line %d: %w", ln+1, err)
			}
			st.entry.ID = s
			st.section = "msgid"
			st.hasAny = true
		case strings.HasPrefix(line, "msgstr["):
			end := strings.Index(line, "]")
			if end < 0 {
				return nil, fmt.Errorf("po line %d: malformed msgstr index", ln+1)
			}
			idx, err := strconv.Atoi(line[len("msgstr["):end])
			if err != nil {
				return nil, fmt.Errorf("po line %d: %w", ln+1, err)
			}
			s, err := poString(line[end+1:])
			if err != nil {
				return nil, fmt.Errorf("po line %d: %w", ln+1, err)
			}
			st.plurals[idx] = s
			st.section = "msgstr[N]"
			st.pluralIdx = idx
			st.hasAny = true
		case strings.HasPrefix(line, "msgstr"):
			s, err := poString(line[len("msgstr"):])
			if err != nil {
				return nil, fmt.Errorf("po line %d: %w", ln+1, err)
			}
			st.entry.Singular = s
			st.section = "msgstr"
			st.hasAny = true
		case strings.HasPrefix(line, "\""):
			s, err := poString(line)
			if err != nil {
				return nil, fmt.Errorf("po line %d: %w", ln+1, err)
			}
			switch st.section {
			case "msgctxt":
				st.entry.Context += s
			case "msgid":
				st.entry.ID += s
			case "msgid_plural":
				st.entry.PluralID += s
			case "msgstr":
				st.entry.Singular += s
			case "msgstr[N]":
				st.plurals[st.pluralIdx] += s
			default:
				return nil, fmt.Errorf("po line %d: stray string continuation", ln+1)
			}
		default:
			return nil, fmt.Errorf("po line %d: unrecognized content %q", ln+1, line)
		}
	}
	flush()
	return res, nil
}

// poString parses a (possibly quoted) PO string fragment.
func poString(s string) (string, error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "\"") {
		return "", fmt.Errorf("expected quoted string, got %q", s)
	}
	var out strings.Builder
	i := 1
	for i < len(s) {
		c := s[i]
		switch c {
		case '"':
			if strings.TrimSpace(s[i+1:]) != "" {
				return "", fmt.Errorf("trailing content after string")
			}
			return out.String(), nil
		case '\\':
			i++
			if i >= len(s) {
				return "", fmt.Errorf("unterminated escape")
			}
			switch s[i] {
			case 'n':
				out.WriteByte('\n')
			case 't':
				out.WriteByte('\t')
			case 'r':
				out.WriteByte('\r')
			case '"':
				out.WriteByte('"')
			case '\\':
				out.WriteByte('\\')
			default:
				return "", fmt.Errorf("unsupported escape \\%c", s[i])
			}
		default:
			out.WriteByte(c)
		}
		i++
	}
	return "", fmt.Errorf("unterminated string")
}

func splitCommaList(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func serializePO(r *model.Resource) ([]byte, error) {
	var b strings.Builder
	b.WriteString("msgid \"\"\nmsgstr \"\"\n")
	b.WriteString("\"Content-Type: text/plain; charset=UTF-8\\n\"\n")
	for _, e := range r.Entries {
		b.WriteString("\n")
		for _, c := range e.Comments {
			b.WriteString("# " + c + "\n")
		}
		for _, c := range e.Extracted {
			b.WriteString("#. " + c + "\n")
		}
		if len(e.References) > 0 {
			b.WriteString("#: " + strings.Join(e.References, " ") + "\n")
		}
		if len(e.Flags) > 0 {
			b.WriteString("#, " + strings.Join(e.Flags, ", ") + "\n")
		}
		if e.Context != "" {
			writePOString(&b, "msgctxt", e.Context)
		}
		writePOString(&b, "msgid", e.ID)
		if e.HasPlural() {
			pluralID := e.PluralID
			if pluralID == "" {
				pluralID = e.ID
			}
			writePOString(&b, "msgid_plural", pluralID)
			idxs := pluralIndexes(e)
			for _, i := range idxs {
				v := e.Plurals[i]
				if i == 0 && v == "" {
					v = e.Singular // msgstr[0] is the singular translation
				}
				writePOString(&b, "msgstr["+strconv.Itoa(i)+"]", v)
			}
		} else {
			writePOString(&b, "msgstr", e.Singular)
		}
	}
	return []byte(b.String()), nil
}

func pluralIndexes(e model.Entry) []int {
	set := map[int]bool{0: true}
	for i := range e.Plurals {
		set[i] = true
	}
	idxs := make([]int, 0, len(set))
	for i := range set {
		idxs = append(idxs, i)
	}
	sort.Ints(idxs)
	return idxs
}

func writePOString(b *strings.Builder, keyword, value string) {
	if !strings.ContainsAny(value, "\n") {
		b.WriteString(keyword + " " + poQuote(value) + "\n")
		return
	}
	b.WriteString(keyword + " \"\"\n")
	for _, line := range strings.SplitAfter(value, "\n") {
		if line == "" {
			continue
		}
		b.WriteString(poQuote(line) + "\n")
	}
}

func poQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, c := range s {
		switch c {
		case '\n':
			b.WriteString("\\n")
		case '\t':
			b.WriteString("\\t")
		case '\r':
			b.WriteString("\\r")
		case '"':
			b.WriteString("\\\"")
		case '\\':
			b.WriteString("\\\\")
		default:
			b.WriteRune(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}
