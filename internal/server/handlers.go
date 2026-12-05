package server

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"unicode/utf8"

	"locale-match-explainer/internal/search"
)

type searchBody struct {
	Query         string           `json:"query"`
	Locale        string           `json:"locale"`
	Filters       map[string]*bool `json:"filters"`
	SimulateError bool             `json:"simulateError"`
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	requestID := s.nextRequestID()
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, APIError{
			Code: "method_not_allowed", Message: "搜索接口仅支持 POST",
		}, requestID)
		return
	}
	var body searchBody
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, APIError{
			Code: "invalid_json", Message: "请求体不是合法 JSON：" + err.Error(),
		}, requestID)
		return
	}
	body.Query = strings.TrimSpace(body.Query)
	if utf8.RuneCountInString(body.Query) > 80 {
		writeAPIError(w, http.StatusUnprocessableEntity, APIError{
			Code: "query_too_long", Message: "查询最多 80 个字符",
		}, requestID)
		return
	}
	if body.Locale == "" {
		body.Locale = "fr-FR"
	}
	if !search.IsSupportedLocale(body.Locale) {
		writeAPIError(w, http.StatusUnprocessableEntity, APIError{
			Code: "unsupported_locale", Message: "不支持的 locale：" + body.Locale,
		}, requestID)
		return
	}
	filters, err := filtersFromJSON(body.Filters)
	if err != nil {
		writeAPIError(w, http.StatusUnprocessableEntity, APIError{
			Code: "invalid_filter", Message: err.Error(),
		}, requestID)
		return
	}
	if body.SimulateError {
		writeAPIError(w, http.StatusServiceUnavailable, APIError{
			Code:      "stub_accent_interpreter_failure",
			Message:   "重音匹配解释器接口桩生成的候选出错场景。查询与过滤条件已保留，可在本地重试。",
			Retryable: true,
			Candidate: &ErrorCandidate{
				Name:         "重音匹配解释器",
				Scenario:     "accent_interpreter_partial_result",
				Hint:         "模拟上游在解释重音贡献时中断；不返回半成品结果。",
				RetryLocally: true,
			},
		}, requestID)
		return
	}

	s.mu.RLock()
	records := searchSnapshot(s.records)
	revision := s.revision
	s.mu.RUnlock()
	engine := search.NewEngine(records, revision)
	response := engine.Search(body.Query, body.Locale, filters)
	writeOK(w, http.StatusOK, response)
}

func filtersFromJSON(raw map[string]*bool) (search.Filters, error) {
	filters := search.AllFilters(true)
	for key, value := range raw {
		if value == nil {
			continue
		}
		factor := search.FactorKey(key)
		if _, ok := search.FactorSpecByKey(factor); !ok {
			return filters, fmt.Errorf("未知匹配因素：%s", key)
		}
		filters.Set(factor, *value)
	}
	return filters, nil
}

func (s *Server) handleRecords(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, APIError{
			Code: "method_not_allowed", Message: "记录接口仅支持 GET",
		}, "")
		return
	}
	locale := r.URL.Query().Get("locale")
	if locale == "" {
		locale = "fr-FR"
	}
	if !search.IsSupportedLocale(locale) {
		writeAPIError(w, http.StatusUnprocessableEntity, APIError{
			Code: "unsupported_locale", Message: "不支持的 locale：" + locale,
		}, "")
		return
	}
	s.mu.RLock()
	records := searchSnapshot(s.records)
	revision := s.revision
	s.mu.RUnlock()
	type localizedRecord struct {
		ID       string                  `json:"id"`
		Kind     string                  `json:"kind"`
		Emoji    string                  `json:"emoji"`
		Revision int                     `json:"revision"`
		Content  search.LocalizedContent `json:"content"`
		Locale   string                  `json:"locale"`
	}
	items := make([]localizedRecord, 0, len(records))
	for _, record := range records {
		content, ok := localizedContent(record, locale)
		if !ok {
			continue
		}
		items = append(items, localizedRecord{
			ID: record.ID, Kind: record.Kind, Emoji: record.Emoji,
			Revision: record.Revision, Content: content, Locale: locale,
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	writeOK(w, http.StatusOK, map[string]interface{}{
		"locale":          locale,
		"recordsRevision": revision,
		"records":         items,
	})
}

type mergeBody struct {
	RecordID string `json:"recordId"`
	Locale   string `json:"locale"`
	Kind     string `json:"kind"`
}

func (s *Server) handleMerge(w http.ResponseWriter, r *http.Request) {
	requestID := s.nextRequestID()
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, APIError{
			Code: "method_not_allowed", Message: "合并接口仅支持 POST",
		}, requestID)
		return
	}
	var body mergeBody
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, APIError{
			Code: "invalid_json", Message: "请求体不是合法 JSON：" + err.Error(),
		}, requestID)
		return
	}
	if body.Locale == "" {
		body.Locale = "fr-FR"
	}
	if !search.IsSupportedLocale(body.Locale) {
		writeAPIError(w, http.StatusUnprocessableEntity, APIError{
			Code: "unsupported_locale", Message: "不支持的 locale：" + body.Locale,
		}, requestID)
		return
	}
	if body.Kind != "object" && body.Kind != "condition" {
		writeAPIError(w, http.StatusUnprocessableEntity, APIError{
			Code: "invalid_merge_kind", Message: "合并类型必须是 object 或 condition",
		}, requestID)
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	index := -1
	for i := range s.records {
		if s.records[i].ID == body.RecordID {
			index = i
			break
		}
	}
	if index < 0 {
		writeAPIError(w, http.StatusNotFound, APIError{
			Code: "record_not_found", Message: "找不到对象：" + body.RecordID,
		}, requestID)
		return
	}
	s.mergeCounter++
	previousRevision := s.revision
	s.revision++
	changedFields := []string{}
	mergeID := fmt.Sprintf("merge-%d", s.mergeCounter)
	if body.Kind == "object" {
		record := &s.records[index]
		record.Revision++
		content := record.Localized[body.Locale]
		if content.Title == "" {
			content = record.Localized["en-US"]
		}
		content.Subtitle = strings.TrimSpace(content.Subtitle + " · 后台合并 " + mergeID)
		content.Aliases = append(content.Aliases, mergeID)
		record.Localized[body.Locale] = content
		changedFields = []string{"subtitle", "aliases", "revision"}
	}
	s.engine.SetRecords(s.records, s.revision)
	writeOK(w, http.StatusOK, map[string]interface{}{
		"mergeId":          mergeID,
		"kind":             body.Kind,
		"recordId":         body.RecordID,
		"stableId":         body.RecordID,
		"locale":           body.Locale,
		"previousRevision": previousRevision,
		"newRevision":      s.revision,
		"changedFields":    changedFields,
		"message":          "后台合并已接收；对象 ID 与排序键保持不变。",
	})
}

func (s *Server) handleErrorCandidates(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, APIError{
			Code: "method_not_allowed", Message: "错误候选接口仅支持 GET",
		}, "")
		return
	}
	writeOK(w, http.StatusOK, map[string]interface{}{
		"candidates": errorCandidates(),
	})
}

func (s *Server) handleStubFailure(w http.ResponseWriter, r *http.Request) {
	requestID := s.nextRequestID()
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, APIError{
			Code: "method_not_allowed", Message: "错误桩仅支持 POST",
		}, requestID)
		return
	}
	writeAPIError(w, http.StatusServiceUnavailable, APIError{
		Code:      "stub_accent_interpreter_failure",
		Message:   "重音匹配解释器接口桩生成的候选出错场景，可在本地重试。",
		Retryable: true,
		Candidate: &ErrorCandidate{
			Name:         "重音匹配解释器",
			Scenario:     "accent_interpreter_partial_result",
			Hint:         "不返回半成品结果；重试复用同一查询和过滤状态。",
			RetryLocally: true,
		},
	}, requestID)
}

func searchSnapshot(records []search.Record) []search.Record {
	cloned := make([]search.Record, len(records))
	for i, record := range records {
		cloned[i] = record
		cloned[i].Localized = make(map[string]search.LocalizedContent, len(record.Localized))
		for locale, content := range record.Localized {
			content.Aliases = append([]string(nil), content.Aliases...)
			content.Tags = append([]string(nil), content.Tags...)
			cloned[i].Localized[locale] = content
		}
	}
	return cloned
}

func localizedContent(record search.Record, locale string) (search.LocalizedContent, bool) {
	if content, ok := record.Localized[locale]; ok {
		return content, true
	}
	if content, ok := record.Localized["en-US"]; ok {
		return content, true
	}
	locales := make([]string, 0, len(record.Localized))
	for candidate := range record.Localized {
		locales = append(locales, candidate)
	}
	sort.Strings(locales)
	if len(locales) == 0 {
		return search.LocalizedContent{}, false
	}
	return record.Localized[locales[0]], true
}
