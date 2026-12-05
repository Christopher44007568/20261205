package i18n

import (
	"fmt"
	"strconv"
	"strings"

	"a11y-announcer/backend/internal/plural"
)

// Format renders the message identified by messageID in locale, applying
// ICU-MessageFormat-style plural rules and {name} placeholder substitution.
func Format(locale, messageID string, args map[string]string) (string, error) {
	tmpl, ok := Lookup(locale, messageID)
	if !ok {
		return "", fmt.Errorf("i18n: unknown message %q for locale %q", messageID, locale)
	}
	return renderTemplate(locale, tmpl, args, "")
}

// node is one piece of a parsed template.
type node interface {
	render(locale string, args map[string]string, offsetValue string) (string, error)
}

type textNode string

func (t textNode) render(_ string, _ map[string]string, _ string) (string, error) {
	return string(t), nil
}

type argNode struct{ name string }

func (a argNode) render(_ string, args map[string]string, _ string) (string, error) {
	value, ok := args[a.name]
	if !ok {
		return "", fmt.Errorf("i18n: missing argument %q", a.name)
	}
	return value, nil
}

type pluralNode struct {
	argName  string
	branches map[plural.Category][]node
}

func (p pluralNode) render(locale string, args map[string]string, offsetValue string) (string, error) {
	value, ok := args[p.argName]
	if !ok {
		return "", fmt.Errorf("i18n: missing plural argument %q", p.argName)
	}
	category := plural.Select(locale, value)
	branch, ok := p.branches[category]
	if !ok {
		branch = p.branches[plural.Other]
	}
	var b strings.Builder
	for _, n := range branch {
		offset := offsetValue
		if _, isHash := n.(hashNode); isHash {
			offset = value
		}
		out, err := n.render(locale, args, offset)
		if err != nil {
			return "", err
		}
		b.WriteString(out)
	}
	return b.String(), nil
}

type hashNode struct{}

func (hashNode) render(_ string, _ map[string]string, offsetValue string) (string, error) {
	if offsetValue == "" {
		return "#", nil
	}
	return offsetValue, nil
}

// parseTemplate compiles a template into nodes.
func parseTemplate(locale, tmpl string) ([]node, error) {
	var nodes []node
	var text strings.Builder
	flush := func() {
		if text.Len() > 0 {
			nodes = append(nodes, textNode(text.String()))
			text.Reset()
		}
	}
	for i := 0; i < len(tmpl); i++ {
		switch tmpl[i] {
		case '{':
			flush()
			closeIdx, inner, err := matchBrace(tmpl, i)
			if err != nil {
				return nil, err
			}
			n, err := parseBrace(locale, inner)
			if err != nil {
				return nil, err
			}
			nodes = append(nodes, n)
			i = closeIdx
		case '#':
			flush()
			nodes = append(nodes, hashNode{})
		default:
			text.WriteByte(tmpl[i])
		}
	}
	flush()
	return nodes, nil
}

// matchBrace returns the index of the closing brace and the inner content.
func matchBrace(tmpl string, open int) (int, string, error) {
	depth := 0
	for i := open; i < len(tmpl); i++ {
		switch tmpl[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i, tmpl[open+1 : i], nil
			}
		}
	}
	return 0, "", fmt.Errorf("i18n: unbalanced '{' in template %q", tmpl)
}

func parseBrace(locale, inner string) (node, error) {
	parts := splitTopLevelCommas(inner)
	if len(parts) == 1 {
		return argNode{name: strings.TrimSpace(parts[0])}, nil
	}
	if len(parts) >= 3 && strings.TrimSpace(parts[1]) == "plural" {
		pn := pluralNode{argName: strings.TrimSpace(parts[0]), branches: map[plural.Category][]node{}}
		options := strings.TrimSpace(strings.Join(parts[2:], ","))
		for len(options) > 0 {
			options = strings.TrimLeft(options, " \t")
			if len(options) == 0 {
				break
			}
			space := strings.IndexAny(options, " \t")
			if space < 0 {
				return nil, fmt.Errorf("i18n: malformed plural branch %q", options)
			}
			category := plural.Category(options[:space])
			rest := strings.TrimLeft(options[space:], " \t")
			if len(rest) == 0 || rest[0] != '{' {
				return nil, fmt.Errorf("i18n: plural branch %q has no body", category)
			}
			closeIdx, body, err := matchBrace(rest, 0)
			if err != nil {
				return nil, err
			}
			branch, err := parseTemplate(locale, body)
			if err != nil {
				return nil, err
			}
			pn.branches[category] = branch
			options = strings.TrimLeft(rest[closeIdx+1:], " \t")
		}
		return pn, nil
	}
	return nil, fmt.Errorf("i18n: unsupported placeholder {%s}", inner)
}

// splitTopLevelCommas splits on commas that are not nested inside braces.
func splitTopLevelCommas(s string) []string {
	var parts []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	parts = append(parts, s[start:])
	return parts
}

func renderTemplate(locale, tmpl string, args map[string]string, offsetValue string) (string, error) {
	nodes, err := parseTemplate(locale, tmpl)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, n := range nodes {
		out, err := n.render(locale, args, offsetValue)
		if err != nil {
			return "", err
		}
		b.WriteString(out)
	}
	return b.String(), nil
}

// QuoteNumber renders a numeric argument the same way on both sides:
// plain integer/fraction text without scientific notation.
func QuoteNumber(n int) string { return strconv.Itoa(n) }
