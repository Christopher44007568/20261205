package formats

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"i18nconv/internal/model"
)

// JSON uses flat i18next-style keys:
//
//	"key"                  singular translation
//	"key_plural"           plural translation (index 1)
//	"key_plural_2"         plural translation (index 2)
//	"key_ctx"              translation with context "ctx"
//	"key_ctx_plural"       plural with context
//
// A reserved top-level object "@meta" carries plural source ids and the
// explicit id/context split for every key, so keys containing "_" round-trip
// unambiguously:
//
//	"@meta": {"plural_ids": {...}, "contexts": {"key_ctx": "ctx"}}
//
// JSON cannot carry comments, references or flags; the capability matrix
// reports those fields as unsupported.

const jsonMetaKey = "@meta"

type jsonMeta struct {
	PluralIDs map[string]string `json:"plural_ids,omitempty"`
	Contexts  map[string]string `json:"contexts,omitempty"`
}

func parseJSON(content []byte) (*model.Resource, error) {
	dec := json.NewDecoder(bytes.NewReader(content))
	dec.UseNumber()
	var raw map[string]json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("json parse: %w", err)
	}

	meta := jsonMeta{PluralIDs: map[string]string{}, Contexts: map[string]string{}}
	if rawMeta, ok := raw[jsonMetaKey]; ok {
		if err := json.Unmarshal(rawMeta, &meta); err != nil {
			return nil, fmt.Errorf("json parse @meta: %w", err)
		}
		if meta.PluralIDs == nil {
			meta.PluralIDs = map[string]string{}
		}
		if meta.Contexts == nil {
			meta.Contexts = map[string]string{}
		}
		delete(raw, jsonMetaKey)
	}

	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	entries := map[string]*model.Entry{}
	order := []string{}
	get := func(id, ctx string) *model.Entry {
		key := id
		if ctx != "" {
			key = ctx + "\x04" + id
		}
		if e, ok := entries[key]; ok {
			return e
		}
		e := &model.Entry{ID: id, Context: ctx}
		entries[key] = e
		order = append(order, key)
		return e
	}

	for _, flatKey := range keys {
		var s string
		if err := json.Unmarshal(raw[flatKey], &s); err != nil {
			return nil, fmt.Errorf("json key %q: expected string value: %w", flatKey, err)
		}
		id, ctx, pluralIdx := splitJSONKey(flatKey, meta.Contexts)
		e := get(id, ctx)
		if pluralIdx < 0 {
			e.Singular = s
		} else {
			if e.Plurals == nil {
				e.Plurals = map[int]string{}
			}
			e.Plurals[pluralIdx] = s
		}
	}

	res := &model.Resource{Format: JSON}
	for _, key := range order {
		e := entries[key]
		if pid, ok := meta.PluralIDs[jsonFlatKey(e.ID, e.Context, -1)]; ok {
			e.PluralID = pid
		}
		res.Entries = append(res.Entries, *e)
	}
	return res, nil
}

// splitJSONKey splits a flat key into id, context and plural index.
// pluralIdx is -1 for the singular form.
func splitJSONKey(flat string, contexts map[string]string) (id, ctx string, pluralIdx int) {
	pluralIdx = -1
	// Prefer the singular base keys recorded in @meta: pick the longest one
	// that matches the flat key exactly or as a plural prefix. This keeps
	// ids that themselves contain "_plural" or "_" unambiguous.
	best := ""
	for base := range contexts {
		if flat == base || strings.HasPrefix(flat, base+"_plural") {
			if len(base) > len(best) {
				best = base
			}
		}
	}
	if best != "" {
		pluralIdx = parsePluralSuffix(flat[len(best):])
		ctx = contexts[best]
		if ctx == "" {
			return best, "", pluralIdx
		}
		return strings.TrimSuffix(best, "_"+ctx), ctx, pluralIdx
	}
	base := flat
	if i := strings.Index(base, "_plural"); i >= 0 {
		suffix := base[i+len("_plural"):]
		if suffix == "" {
			pluralIdx = 1
			base = base[:i]
		} else if strings.HasPrefix(suffix, "_") && isDigits(suffix[1:]) {
			pluralIdx = atoi(suffix[1:])
			base = base[:i]
		}
	}
	if i := strings.LastIndex(base, "_"); i > 0 && i < len(base)-1 {
		id, ctx = base[:i], base[i+1:]
		return id, ctx, pluralIdx
	}
	return base, "", pluralIdx
}

// parsePluralSuffix maps "_plural" to 1 and "_plural_N" to N; anything else
// (including the empty string) yields -1 for the singular form.
func parsePluralSuffix(s string) int {
	if s == "_plural" {
		return 1
	}
	if strings.HasPrefix(s, "_plural_") && isDigits(s[len("_plural_"):]) {
		return atoi(s[len("_plural_"):])
	}
	return -1
}

func jsonFlatKey(id, ctx string, pluralIdx int) string {
	k := id
	if ctx != "" {
		k += "_" + ctx
	}
	switch {
	case pluralIdx == 1:
		k += "_plural"
	case pluralIdx > 1:
		k += "_plural_" + itoa(pluralIdx)
	}
	return k
}

func serializeJSON(r *model.Resource) ([]byte, error) {
	out := map[string]string{}
	meta := jsonMeta{PluralIDs: map[string]string{}, Contexts: map[string]string{}}
	for _, e := range r.Entries {
		singularKey := jsonFlatKey(e.ID, e.Context, -1)
		out[singularKey] = e.Singular
		meta.Contexts[singularKey] = e.Context
		for idx, v := range e.Plurals {
			out[jsonFlatKey(e.ID, e.Context, idx)] = v
		}
		if e.PluralID != "" {
			meta.PluralIDs[singularKey] = e.PluralID
		}
	}

	keys := make([]string, 0, len(out))
	for k := range out {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var buf bytes.Buffer
	buf.WriteString("{\n")
	first := true
	if len(meta.PluralIDs) > 0 || len(meta.Contexts) > 0 {
		b, err := json.Marshal(meta)
		if err != nil {
			return nil, err
		}
		mk, _ := json.Marshal(jsonMetaKey)
		buf.WriteString("  " + string(mk) + ": " + string(b))
		first = false
	}
	for _, k := range keys {
		if !first {
			buf.WriteString(",\n")
		}
		first = false
		kb, _ := json.Marshal(k)
		vb, _ := json.Marshal(out[k])
		buf.WriteString("  " + string(kb) + ": " + string(vb))
	}
	buf.WriteString("\n}\n")
	return buf.Bytes(), nil
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	digits := []byte{}
	for i > 0 {
		digits = append([]byte{byte('0' + i%10)}, digits...)
		i /= 10
	}
	return string(digits)
}
