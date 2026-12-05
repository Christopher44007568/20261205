package langpack

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Request is a transport-agnostic module/manifest fetch description.
type Request struct {
	URL      string
	Resource string // concrete resource name recorded in diagnostics/errors
	Lang     string
	Module   string
	Version  string // pinned manifest version
	Kind     string // "manifest" | "module"
}

// Response is the minimal HTTP response surface the loader needs.
type Response struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

// Fetcher abstracts HTTP so tests can inject deterministic transports and the
// same loader logic runs against the Go mock server in production.
type Fetcher interface {
	Fetch(ctx context.Context, req Request) (*Response, error)
}

// FetchError carries a structured code and the concrete resource name.
type FetchError struct {
	Code     string
	Resource string
	Status   int
	Message  string
}

func (e *FetchError) Error() string {
	if e.Resource != "" {
		return fmt.Sprintf("%s: %s (%s)", e.Code, e.Message, e.Resource)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// HTTPFetcher is the default stdlib Fetcher.
type HTTPFetcher struct {
	Client *http.Client
}

// NewHTTPFetcher returns an HTTPFetcher with a sane timeout.
func NewHTTPFetcher() *HTTPFetcher {
	return &HTTPFetcher{Client: &http.Client{Timeout: 15 * time.Second}}
}

// Fetch implements Fetcher. Non-2xx responses return both the Response (when
// available) and a *FetchError parsed from the mock error envelope.
func (f *HTTPFetcher) Fetch(ctx context.Context, req Request) (*Response, error) {
	client := f.Client
	if client == nil {
		client = http.DefaultClient
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, req.URL, nil)
	if err != nil {
		return nil, &FetchError{Code: CodeFetchFailed, Resource: req.Resource, Message: err.Error()}
	}
	httpReq.Header.Set("Accept", "application/json")
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, &FetchError{Code: CodeFetchFailed, Resource: req.Resource, Message: err.Error()}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return &Response{StatusCode: resp.StatusCode, Header: resp.Header.Clone(), Body: body},
			&FetchError{Code: CodeFetchFailed, Resource: req.Resource, Status: resp.StatusCode, Message: err.Error()}
	}
	out := &Response{StatusCode: resp.StatusCode, Header: resp.Header.Clone(), Body: body}
	if resp.StatusCode >= 400 {
		var envelope struct {
			OK    bool `json:"ok"`
			Error struct {
				Code     string `json:"code"`
				Resource string `json:"resource"`
				Message  string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(body, &envelope)
		code := envelope.Error.Code
		if code == "" {
			code = CodeFetchFailed
		}
		resource := envelope.Error.Resource
		if resource == "" {
			resource = req.Resource
		}
		message := envelope.Error.Message
		if message == "" {
			message = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return out, &FetchError{Code: code, Resource: resource, Status: resp.StatusCode, Message: message}
	}
	return out, nil
}

// ResolveResource expands a resource template against the pinned version/lang.
func ResolveResource(template, version, lang, moduleID string) string {
	r := strings.NewReplacer(
		"{version}", version,
		"{lang}", lang,
		"{module}", moduleID,
		"{id}", moduleID,
	)
	return r.Replace(template)
}

// ModuleURL joins the base origin with a resolved resource template.
func ModuleURL(baseURL, template, version, lang, moduleID string) string {
	resolved := ResolveResource(template, version, lang, moduleID)
	return strings.TrimRight(baseURL, "/") + "/" + strings.TrimLeft(resolved, "/")
}

// ManifestURL builds the manifest endpoint URL for an optional version query.
func ManifestURL(baseURL, version string) string {
	u := strings.TrimRight(baseURL, "/") + "/api/manifest"
	if version != "" {
		u += "?version=" + url.QueryEscape(version)
	}
	return u
}

// FallbackModule is the local baseline content for one module.
type FallbackModule struct {
	Revision int64             `json:"revision"`
	Strings  map[string]string `json:"strings"`
}

// FallbackProvider supplies bundled local fallback content.
type FallbackProvider interface {
	FallbackModule(lang, moduleID string) (FallbackModule, bool)
}

// MapFallback is an in-memory lang -> module -> fallback provider.
type MapFallback map[string]map[string]FallbackModule

// FallbackModule implements FallbackProvider.
func (m MapFallback) FallbackModule(lang, moduleID string) (FallbackModule, bool) {
	mods, ok := m[lang]
	if !ok {
		return FallbackModule{}, false
	}
	fm, ok := mods[moduleID]
	return fm, ok
}

type fallbackFile struct {
	Schema   string                    `json:"schema"`
	Lang     string                    `json:"lang"`
	Revision int64                     `json:"revision"`
	Modules  map[string]FallbackModule `json:"modules"`
}

// LoadFallbackDir reads testdata/fallback/<lang>.json files into a MapFallback.
func LoadFallbackDir(dir string) (MapFallback, error) {
	out := MapFallback{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		body, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		var f fallbackFile
		if err := json.Unmarshal(body, &f); err != nil {
			return nil, fmt.Errorf("parse fallback %s: %w", entry.Name(), err)
		}
		lang := f.Lang
		if lang == "" {
			lang = strings.TrimSuffix(entry.Name(), ".json")
		}
		out[lang] = f.Modules
	}
	return out, nil
}
