package i18n

// Message IDs shared by the Go simulator and the web announcer so that the
// two sides can reconcile against the same reproducible samples.
const (
	MsgSaveSucceeded = "save.succeeded"
	MsgSaveFailed    = "save.failed"
	MsgFilterApplied = "filter.applied"
	MsgBatchSummary  = "batch.summary"
	MsgBatchFailed   = "batch.failed"
	MsgErrorGeneric  = "error.generic"
)

// Locales supported by the simulator.
var Locales = []string{"en", "zh", "pl"}

var catalog = map[string]map[string]string{
	"en": {
		MsgSaveSucceeded: "Saved successfully.",
		MsgSaveFailed:    "Save failed: {detail}.",
		MsgFilterApplied: "Filter applied: {count, plural, one {# matching record} other {# matching records}}.",
		MsgBatchSummary:  "Batch {batchId}: {succeeded, plural, one {# record succeeded} other {# records succeeded}}, {failed, plural, one {# record failed} other {# records failed}}.",
		MsgBatchFailed:   "Batch {batchId} failed: {detail}.",
		MsgErrorGeneric:  "An error occurred: {detail}.",
	},
	"zh": {
		MsgSaveSucceeded: "保存成功。",
		MsgSaveFailed:    "保存失败：{detail}。",
		MsgFilterApplied: "已应用筛选：{count} 条匹配记录。",
		MsgBatchSummary:  "批次 {batchId}：成功 {succeeded} 条，失败 {failed} 条。",
		MsgBatchFailed:   "批次 {batchId} 失败：{detail}。",
		MsgErrorGeneric:  "发生错误：{detail}。",
	},
	"pl": {
		MsgSaveSucceeded: "Zapisano pomyślnie.",
		MsgSaveFailed:    "Nie udało się zapisać: {detail}.",
		MsgFilterApplied: "Zastosowano filtr: {count, plural, one {# pasujący rekord} few {# pasujące rekordy} many {# pasujących rekordów} other {# pasującego rekordu}}.",
		MsgBatchSummary:  "Partia {batchId}: {succeeded, plural, one {# rekord udał się} few {# rekordy udały się} many {# rekordów udało się} other {# rekordu udało się}}, {failed, plural, one {# rekord nie udał się} few {# rekordy nie udały się} many {# rekordów nie udało się} other {# rekordu nie udało się}}.",
		MsgBatchFailed:   "Partia {batchId} nie powiodła się: {detail}.",
		MsgErrorGeneric:  "Wystąpił błąd: {detail}.",
	},
}

// Lookup returns the raw template for a locale/message ID pair.
func Lookup(locale, messageID string) (string, bool) {
	messages, ok := catalog[locale]
	if !ok {
		return "", false
	}
	tmpl, ok := messages[messageID]
	return tmpl, ok
}
