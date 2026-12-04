package formats

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"

	"i18nconv/internal/model"
)

// CSV layout:
//
//	key,context,plural_id,singular,plural_1..plural_N,comment
//
// The number of plural columns adapts to the widest entry. The comment
// column carries translator comments joined by newlines. Extracted
// comments, references and flags are not representable.

const csvMaxPlurals = 6

func csvHeader(nPlurals int) []string {
	h := []string{"key", "context", "plural_id", "singular"}
	for i := 1; i <= nPlurals; i++ {
		h = append(h, "plural_"+strconv.Itoa(i))
	}
	return append(h, "comment")
}

func parseCSV(content []byte) (*model.Resource, error) {
	r := csv.NewReader(bytes.NewReader(content))
	r.TrimLeadingSpace = true
	r.FieldsPerRecord = -1

	header, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("csv: reading header: %w", err)
	}
	col := map[string]int{}
	pluralCols := map[int]int{}
	for i, name := range header {
		name = strings.TrimSpace(name)
		if strings.HasPrefix(name, "plural_") && isDigits(name[len("plural_"):]) {
			n, err := strconv.Atoi(name[len("plural_"):])
			if err != nil {
				return nil, fmt.Errorf("csv: bad plural column %q", name)
			}
			pluralCols[n] = i
			continue
		}
		col[name] = i
	}
	for _, required := range []string{"key", "singular"} {
		if _, ok := col[required]; !ok {
			return nil, fmt.Errorf("csv: missing required column %q", required)
		}
	}

	field := func(rec []string, name string) string {
		i, ok := col[name]
		if !ok || i >= len(rec) {
			return ""
		}
		return rec[i]
	}

	res := &model.Resource{Format: CSV}
	line := 1
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		line++
		if err != nil {
			return nil, fmt.Errorf("csv line %d: %w", line, err)
		}
		e := model.Entry{
			ID:       field(rec, "key"),
			Context:  field(rec, "context"),
			PluralID: field(rec, "plural_id"),
			Singular: field(rec, "singular"),
		}
		if c := field(rec, "comment"); c != "" {
			e.Comments = strings.Split(c, "\n")
		}
		for n, i := range pluralCols {
			if i < len(rec) && rec[i] != "" {
				if e.Plurals == nil {
					e.Plurals = map[int]string{}
				}
				e.Plurals[n] = rec[i]
			}
		}
		if e.ID == "" && e.Context == "" {
			continue
		}
		res.Entries = append(res.Entries, e)
	}
	return res, nil
}

func serializeCSV(r *model.Resource) ([]byte, error) {
	maxPlural := 0
	for _, e := range r.Entries {
		for i := range e.Plurals {
			if i > maxPlural {
				maxPlural = i
			}
		}
	}
	if maxPlural > csvMaxPlurals {
		return nil, fmt.Errorf("csv: plural index %d exceeds supported maximum %d", maxPlural, csvMaxPlurals)
	}

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.Write(csvHeader(maxPlural)); err != nil {
		return nil, err
	}
	for _, e := range r.Entries {
		rec := []string{e.ID, e.Context, e.PluralID, e.Singular}
		for i := 1; i <= maxPlural; i++ {
			rec = append(rec, e.Plurals[i])
		}
		rec = append(rec, strings.Join(e.Comments, "\n"))
		if err := w.Write(rec); err != nil {
			return nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
