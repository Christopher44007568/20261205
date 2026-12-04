package server

// Paragraph is a bidirectional test fixture served to the editor. The Go
// service only stores and returns these records; all bidi handling lives in
// the browser.
type Paragraph struct {
	ID       string `json:"id"`
	Text     string `json:"text"`
	Language string `json:"language"`
	Dir      string `json:"dir"`
	Note     string `json:"note"`
}

// Corpus returns the built-in mixed-direction test paragraphs. The returned
// slice is freshly allocated so callers cannot mutate the package-level data.
func Corpus() []Paragraph {
	return append([]Paragraph(nil), paragraphs...)
}

var paragraphs = []Paragraph{
	{
		ID:       "mixed-ltr-base",
		Text:     "The price is 42.50 ريال for the book titled «السلام».",
		Language: "en",
		Dir:      "ltr",
		Note:     "LTR paragraph containing an Arabic price and quoted title",
	},
	{
		ID:       "mixed-rtl-base",
		Text:     "اشتريت 3 كتب بسعر 120 ريال من مكتبة (Bookstore) في عام 2026.",
		Language: "ar",
		Dir:      "rtl",
		Note:     "RTL paragraph with European digits and a Latin parenthetical",
	},
	{
		ID:       "zh-ar-mixed",
		Text:     "会议主题「التعاون المشترك」将于 9:30 开始，编号 A-7。",
		Language: "zh",
		Dir:      "ltr",
		Note:     "Chinese paragraph embedding an Arabic phrase, time and label",
	},
	{
		ID:       "punctuation-boundary",
		Text:     "Hello, world! مرحبا بالعالم: 100% خصم.",
		Language: "en",
		Dir:      "ltr",
		Note:     "Punctuation marks sitting on direction boundaries",
	},
	{
		ID:       "digit-neighbors",
		Text:     "رقم الهاتف 010-1234-5678 والسعر ١٢٣٤ ريال.",
		Language: "ar",
		Dir:      "rtl",
		Note:     "Arabic-Indic and European digit runs next to Arabic letters",
	},
	{
		ID:       "ar-start-insertion",
		Text:     "abcمرحبا xyz",
		Language: "en",
		Dir:      "ltr",
		Note:     "Arabic inserted at the start of a Latin word without a space",
	},
	{
		ID:       "tri-script",
		Text:     "中文 English العربية 2026",
		Language: "zh",
		Dir:      "ltr",
		Note:     "Three scripts in one paragraph sharing a number run",
	},
}
