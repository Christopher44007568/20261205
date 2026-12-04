// Package httpapi exposes the local language-aware search/sort simulator over
// HTTP. It serves only local data and can emit simulated failure responses;
// no external network service is ever contacted.
package httpapi

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"

	"linguasort/internal/collation"
	"linguasort/internal/search"
)

//go:embed static
var staticFS embed.FS

// ErrorBody is the JSON shape of every failure response.
type ErrorBody struct {
	Error  string `json:"error"`
	Code   string `json:"code"`
	Locale string `json:"locale,omitempty"`
	Advice string `json:"advice"`
	Local  bool   `json:"local"`
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, code, message, locale, advice string) {
	writeJSON(w, status, ErrorBody{
		Error:  message,
		Code:   code,
		Locale: locale,
		Advice: advice,
		Local:  true,
	})
}

// NewMux builds the simulator's HTTP routes.
func NewMux() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"status":        "ok",
			"local":         true,
			"externalCalls": 0,
		})
	})

	mux.HandleFunc("GET /api/locales", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"locales":      collation.SupportedLocales,
			"fallbackRule": "先精确匹配；再按语言子标签（如 de-AT -> de）；仍不支持时明确回退到 en。",
		})
	})

	mux.HandleFunc("GET /api/directory/search", func(w http.ResponseWriter, r *http.Request) {
		locale := r.URL.Query().Get("locale")
		query := r.URL.Query().Get("q")

		// Deterministic, fully local failure simulation: no network involved.
		switch r.URL.Query().Get("simulate") {
		case "failure":
			writeError(w, http.StatusServiceUnavailable, "SIMULATED_UNAVAILABLE",
				"模拟失败：语言感知搜索排序接口当前不可用（本地模拟器响应，未访问外部服务）。",
				locale, "请稍后重试或取消本次请求；前端会保留当前 locale、查询条件与已选对象。")
			return
		case "bad-locale":
			writeError(w, http.StatusBadRequest, "SIMULATED_BAD_LOCALE",
				"模拟失败：locale 参数被服务端拒绝。",
				locale, "检查 locale 取值；未支持 locale 正常情况下会按明确规则回退而不是报错。")
			return
		}

		if locale == "" {
			writeError(w, http.StatusBadRequest, "MISSING_LOCALE",
				"缺少必填参数 locale。", "", "例如 /api/directory/search?locale=tr&q=istanbul")
			return
		}
		writeJSON(w, http.StatusOK, search.Run(locale, query))
	})

	staticRoot, _ := fs.Sub(staticFS, "static")
	mux.Handle("GET /", http.FileServerFS(staticRoot))
	return mux
}
