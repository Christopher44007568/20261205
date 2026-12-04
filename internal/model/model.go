// Package model defines the canonical intermediate representation for
// translation resources. Every supported format is parsed into a Resource
// and serialized from a Resource, so conversions never go format-to-format
// directly and field loss can be computed against a capability matrix.
package model

// Field names used by the capability matrix and loss reports.
const (
	FieldContext           = "context"
	FieldPlural            = "plural"
	FieldTranslatorComment = "translator_comment"
	FieldExtractedComment  = "extracted_comment"
	FieldReference         = "reference"
	FieldFlag              = "flag"
)

// AllFields lists every expressible field in a stable order.
var AllFields = []string{
	FieldContext,
	FieldPlural,
	FieldTranslatorComment,
	FieldExtractedComment,
	FieldReference,
	FieldFlag,
}

// Entry is a single translatable message.
type Entry struct {
	ID         string         // message id / key (msgid)
	Context    string         // disambiguating context (msgctxt)
	PluralID   string         // plural source form (msgid_plural)
	Singular   string         // singular translation (msgstr or msgstr[0])
	Plurals    map[int]string // plural translations keyed by CLDR index
	Comments   []string       // translator comments (PO "#")
	Extracted  []string       // extracted comments (PO "#.")
	References []string       // source references (PO "#:")
	Flags      []string       // flags (PO "#,")
}

// Key uniquely identifies an entry within a resource.
func (e Entry) Key() string {
	if e.Context == "" {
		return e.ID
	}
	return e.Context + "\x04" + e.ID
}

// HasPlural reports whether the entry carries plural information.
func (e Entry) HasPlural() bool {
	return e.PluralID != "" || len(e.Plurals) > 0
}

// FieldValue returns the values carried by a named field, or nil when the
// entry does not populate that field.
func (e Entry) FieldValue(field string) []string {
	switch field {
	case FieldContext:
		if e.Context != "" {
			return []string{e.Context}
		}
	case FieldPlural:
		if e.HasPlural() {
			out := []string{}
			if e.PluralID != "" {
				out = append(out, "plural_id="+e.PluralID)
			}
			for i := 0; i < maxPluralIndex(e.Plurals)+1 || i == 0; i++ {
				v, ok := e.Plurals[i]
				if i == 0 && !ok {
					v, ok = e.Singular, true // singular doubles as plural[0]
				}
				if ok {
					out = append(out, pluralKey(i)+"="+v)
				}
			}
			return out
		}
	case FieldTranslatorComment:
		return e.Comments
	case FieldExtractedComment:
		return e.Extracted
	case FieldReference:
		return e.References
	case FieldFlag:
		return e.Flags
	}
	return nil
}

func pluralKey(i int) string {
	return "plural[" + itoa(i) + "]"
}

func maxPluralIndex(m map[int]string) int {
	max := -1
	for k := range m {
		if k > max {
			max = k
		}
	}
	return max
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

// Resource is a parsed translation file.
type Resource struct {
	Format  string
	Entries []Entry
}

// Index maps entry keys to entries for diffing.
func (r *Resource) Index() map[string]Entry {
	out := make(map[string]Entry, len(r.Entries))
	for _, e := range r.Entries {
		out[e.Key()] = e
	}
	return out
}
