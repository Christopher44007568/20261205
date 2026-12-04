package compare

// Bundle is one language resource bundle. Items may be in any order;
// alignment is performed by resource key, never by slice position.
type Bundle struct {
	Locale string            `json:"locale"`
	Name   string            `json:"name"`
	RTL    bool              `json:"rtl"`
	Items  map[string]string `json:"items"`
}

// Term is a glossary entry that must be translated consistently.
type Term struct {
	ID            string            `json:"id"`
	Source        string            `json:"source"`
	Translations  map[string]string `json:"translations"`
	CaseSensitive bool              `json:"caseSensitive,omitempty"`
}

// Request is the stable, versioned input contract of the compare service.
type Request struct {
	BaseLocale    string   `json:"baseLocale"`
	Locales       []Bundle `json:"locales"`
	Terms         []Term   `json:"terms"`
	HiddenLocales []string `json:"hiddenLocales,omitempty"`
	LengthWarnPct int      `json:"lengthWarnPct,omitempty"`
}

// Span marks a highlighted substring inside an entry value.
type Span struct {
	Start int    `json:"start"`
	End   int    `json:"end"`
	Kind  string `json:"kind"` // variable | term | term-missing
	Token string `json:"token"`
}

// Diff describes one difference for one key/locale pair.
type Diff struct {
	Type       string `json:"type"` // missing-key | missing-translation | variable | term | length | extra-variable
	Locale     string `json:"locale"`
	Message    string `json:"message"`
	Token      string `json:"token,omitempty"`
	BaseToken  string `json:"baseToken,omitempty"`
	BaseLength int    `json:"baseLength,omitempty"`
	Length     int    `json:"length,omitempty"`
	DeltaPct   int    `json:"deltaPct,omitempty"`
}

// Source records where a difference originated so it can be traced back
// after restoring an older checkpoint.
type Source struct {
	Entry       string `json:"entry"` // compare request id / checkpoint id
	ResourceKey string `json:"resourceKey"`
	Locale      string `json:"locale"`
	Origin      string `json:"origin"` // compare | patch | restore
}

// EntryView is the aligned, per-locale view of one resource key.
type EntryView struct {
	Key         string   `json:"key"`
	Locale      string   `json:"locale"`
	Value       string   `json:"value"`
	Present     bool     `json:"present"`
	IsBase      bool     `json:"isBase"`
	RTL         bool     `json:"rtl"`
	Spans       []Span   `json:"spans"`
	Diffs       []Diff   `json:"diffs"`
	DiffSources []Source `json:"diffSources"`
	Length      int      `json:"length"`
	BaseLength  int      `json:"baseLength"`
	DeltaPct    int      `json:"deltaPct"`
}

// Row aligns one resource key across every requested locale.
type Row struct {
	Key     string      `json:"key"`
	Entries []EntryView `json:"entries"` // order follows Request.Locales
}

// LocaleStat aggregates difference counts for one locale.
type LocaleStat struct {
	Locale        string `json:"locale"`
	Name          string `json:"name"`
	RTL           bool   `json:"rtl"`
	Hidden        bool   `json:"hidden"`
	Complete      bool   `json:"complete"`
	DiffCount     int    `json:"diffCount"`
	MissingKeys   int    `json:"missingKeys"`
	VariableDiffs int    `json:"variableDiffs"`
	TermDiffs     int    `json:"termDiffs"`
	LengthDiffs   int    `json:"lengthDiffs"`
}

// Response is the stable field structure returned by the compare service.
// Field names and nesting are fixed behind SchemaVersion so local retries
// and older clients keep working.
type Response struct {
	SchemaVersion int          `json:"schemaVersion"`
	BaseLocale    string       `json:"baseLocale"`
	Locales       []string     `json:"locales"`
	HiddenLocales []string     `json:"hiddenLocales"`
	Rows          []Row        `json:"rows"`
	Stats         []LocaleStat `json:"stats"`
	TotalDiffs    int          `json:"totalDiffs"`
}
