package icu

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Params holds the local preview parameter values.
type Params map[string]any

// RenderIssue records a non-fatal problem encountered while rendering.
type RenderIssue struct {
	Kind    Kind   `json:"kind"`
	Message string `json:"message"`
	Name    string `json:"name,omitempty"`
}

// RenderResult is the output of Format.
type RenderResult struct {
	Text   string        `json:"text"`
	Issues []RenderIssue `json:"issues"`
}

type renderState struct {
	locale       string
	params       Params
	issues       []RenderIssue
	missing      map[string]bool
	pluralNumber string // formatted number for '#' in the current branch
	pluralOffset int
}

// Format renders a parsed message. Missing parameters do not abort rendering;
// the placeholder is kept verbatim and an issue is recorded.
func Format(src, locale string, params Params) RenderResult {
	nodes, err := Parse(src)
	if err != nil {
		pe, _ := err.(Error)
		return RenderResult{
			Text: "",
			Issues: []RenderIssue{{
				Kind: KindSyntax, Message: pe.Message,
			}},
		}
	}
	st := &renderState{locale: locale, params: params, missing: map[string]bool{}}
	text := st.renderNodes(nodes)
	for name := range st.missing {
		st.issues = append(st.issues, RenderIssue{
			Kind: KindMissingVar, Message: "missing variable: " + name, Name: name,
		})
	}
	if st.issues == nil {
		st.issues = []RenderIssue{}
	}
	sort.SliceStable(st.issues, func(i, j int) bool {
		return st.issues[i].Name < st.issues[j].Name
	})
	return RenderResult{Text: text, Issues: st.issues}
}

func (s *renderState) renderNodes(nodes []Node) string {
	var b strings.Builder
	for _, node := range nodes {
		b.WriteString(s.renderNode(node))
	}
	return b.String()
}

func (s *renderState) renderNode(node Node) string {
	switch node.Kind {
	case KindLiteral:
		return node.Text
	case KindPound:
		if s.pluralNumber != "" {
			return s.pluralNumber
		}
		return "#"
	case KindVar:
		return s.value(node.Name)
	case KindSelect:
		return s.renderSelect(node)
	case KindPlural:
		return s.renderPlural(node)
	}
	return ""
}

func (s *renderState) value(name string) string {
	v, ok := s.params[name]
	if !ok {
		s.missing[name] = true
		return "{" + name + "}"
	}
	return formatValue(v)
}

func formatValue(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case bool:
		return strconv.FormatBool(t)
	case nil:
		return ""
	default:
		return fmt.Sprint(t)
	}
}

func (s *renderState) renderSelect(node Node) string {
	raw, ok := s.params[node.Name]
	key := ""
	if ok {
		key = fmt.Sprint(raw)
	} else {
		s.missing[node.Name] = true
	}
	var fallback *Option
	for i := range node.Options {
		opt := &node.Options[i]
		if opt.Selector == key {
			return s.renderNodes(opt.Nodes)
		}
		if opt.Selector == "other" {
			fallback = opt
		}
	}
	if fallback != nil {
		return s.renderNodes(fallback.Nodes)
	}
	return ""
}

func (s *renderState) renderPlural(node Node) string {
	n, ok := s.intValue(node.Name)
	if !ok {
		s.missing[node.Name] = true
		n = 0
	}
	matched := n - node.Offset
	exactSel := "=" + strconv.Itoa(n)
	category := PluralCategory(s.locale, matched)
	var fallback *Option
	for i := range node.Options {
		opt := &node.Options[i]
		if opt.Selector == exactSel {
			return s.withNumber(matched, node.Offset, func() string {
				return s.renderNodes(opt.Nodes)
			})
		}
		if opt.Selector == category {
			chosen := opt
			return s.withNumber(matched, node.Offset, func() string {
				return s.renderNodes(chosen.Nodes)
			})
		}
		if opt.Selector == "other" {
			fallback = opt
		}
	}
	if fallback != nil {
		return s.withNumber(matched, node.Offset, func() string {
			return s.renderNodes(fallback.Nodes)
		})
	}
	return ""
}

func (s *renderState) withNumber(matched, offset int, fn func() string) string {
	prevNum, prevOff := s.pluralNumber, s.pluralOffset
	s.pluralNumber = strconv.Itoa(matched)
	s.pluralOffset = offset
	out := fn()
	s.pluralNumber, s.pluralOffset = prevNum, prevOff
	return out
}

func (s *renderState) intValue(name string) (int, bool) {
	v, ok := s.params[name]
	if !ok {
		return 0, false
	}
	switch t := v.(type) {
	case int:
		return t, true
	case int64:
		return int(t), true
	case float64:
		return int(t), true
	default:
		return 0, false
	}
}
