// Package langpack implements the dynamic language-pack loader semantics:
// version-pinned manifests, on-demand module loading, versioned caching,
// dependency-gated pending states, atomic snapshot commits, per-module retry,
// local fallback and revision-aware protection of newer unmerged content.
//
// The package is transport-agnostic: callers supply a Fetcher and a
// FallbackProvider. The browser-side ES module web/js/langpack.js is a
// line-by-line semantic port covered by web/test/*.test.js.
package langpack

import "time"

// Status is the lifecycle state of one module inside a load run.
type Status string

const (
	StatusPending  Status = "pending"  // waiting on unresolved dependencies or missing source
	StatusLoading  Status = "loading"  // fetch in flight
	StatusReady    Status = "ready"    // served from the mock server and verified
	StatusCached   Status = "cached"   // served from the versioned cache
	StatusDegraded Status = "degraded" // remote failed; complete local fallback is in use
	StatusFailed   Status = "failed"   // remote failed and no local fallback exists
)

// Source identifies where the effective module content came from.
// An empty Source means the module has no source at all and must display 未知.
type Source string

const (
	SourceServer   Source = "server"
	SourceCache    Source = "cache"
	SourceFallback Source = "local-fallback"
	SourceUnknown  Source = "unknown"
	SourceNone     Source = ""
)

// Structured error codes surfaced in ModuleState.Code and HTTP error envelopes.
const (
	CodeBadManifest     = "BAD_MANIFEST"
	CodeNotFound        = "MODULE_NOT_FOUND"
	CodeFetchFailed     = "MODULE_FETCH_FAILED"
	CodeVersionMismatch = "VERSION_MISMATCH"
	CodeNoSource        = "NO_SOURCE"
	CodeDepUnresolved   = "DEPENDENCY_UNRESOLVED"
	CodeDepCycle        = "DEPENDENCY_CYCLE"
	CodeNotInManifest   = "MODULE_NOT_IN_MANIFEST"
)

// Language describes one selectable locale in the manifest.
type Language struct {
	Code         string `json:"code"`
	Label        string `json:"label"`
	NativeLabel  string `json:"nativeLabel"`
	FallbackLang string `json:"fallbackLang,omitempty"`
}

// ModuleDescriptor is one entry of the manifest module catalog.
// Resource is a URL template with {version}, {lang} and {module} placeholders;
// an empty Resource means the module has no source.
type ModuleDescriptor struct {
	ID         string   `json:"id"`
	Title      string   `json:"title,omitempty"`
	DependsOn  []string `json:"dependsOn,omitempty"`
	Required   bool     `json:"required,omitempty"`
	Resource   string   `json:"resource"`
	Diagnostic string   `json:"diagnostic,omitempty"`
}

// Manifest is the single versioned catalog that pins every module of a switch.
type Manifest struct {
	Schema       string             `json:"schema"`
	Version      string             `json:"version"`
	VersionShort string             `json:"versionShort,omitempty"`
	GeneratedAt  string             `json:"generatedAt,omitempty"`
	DefaultLang  string             `json:"defaultLang"`
	Languages    []Language         `json:"languages"`
	Modules      []ModuleDescriptor `json:"modules"`
}

// Module returns the descriptor for id, or nil.
func (m *Manifest) Module(id string) *ModuleDescriptor {
	if m == nil {
		return nil
	}
	for i := range m.Modules {
		if m.Modules[i].ID == id {
			return &m.Modules[i]
		}
	}
	return nil
}

// ModulePack is the wire payload of one language module resource.
type ModulePack struct {
	Schema          string            `json:"schema"`
	Resource        string            `json:"resource"`
	Lang            string            `json:"lang"`
	Module          string            `json:"module"`
	ManifestVersion string            `json:"manifestVersion"`
	Revision        int64             `json:"revision"`
	GeneratedAt     string            `json:"generatedAt,omitempty"`
	Strings         map[string]string `json:"strings"`
}

// ModuleState is the diagnostic + effective state of one module in a run.
type ModuleState struct {
	Lang      string            `json:"lang"`
	ModuleID  string            `json:"moduleId"`
	Resource  string            `json:"resource"`
	Version   string            `json:"version"`
	Revision  int64             `json:"revision"`
	Status    Status            `json:"status"`
	Source    Source            `json:"source"`
	Code      string            `json:"code,omitempty"`
	Message   string            `json:"message,omitempty"`
	Attempts  int               `json:"attempts"`
	Protected []string          `json:"protectedKeys,omitempty"`
	Keys      map[string]string `json:"keys,omitempty"`
	UpdatedAt time.Time         `json:"updatedAt,omitempty"`
}

// Report summarizes a committed snapshot.
type Report struct {
	Ready         int      `json:"ready"`
	Cached        int      `json:"cached"`
	Degraded      int      `json:"degraded"`
	Failed        int      `json:"failed"`
	Pending       int      `json:"pending"`
	ProtectedKeys []string `json:"protectedKeys,omitempty"`
}

// Snapshot is an immutable, fully-resolved language dictionary.
// The UI is only ever rendered from a committed snapshot, so a switch never
// exposes a mix of old and new module content.
type Snapshot struct {
	Epoch       uint64                  `json:"epoch"`
	Lang        string                  `json:"lang"`
	Version     string                  `json:"version"`
	CommittedAt time.Time               `json:"committedAt"`
	Dict        map[string]string       `json:"dict"`
	Modules     map[string]*ModuleState `json:"modules"`
	Report      Report                  `json:"report"`
}

// Event is an observable loader transition for timelines and tests.
type Event struct {
	Time     time.Time `json:"time"`
	Type     string    `json:"type"`
	Epoch    uint64    `json:"epoch,omitempty"`
	Lang     string    `json:"lang,omitempty"`
	Module   string    `json:"module,omitempty"`
	Version  string    `json:"version,omitempty"`
	Resource string    `json:"resource,omitempty"`
	Code     string    `json:"code,omitempty"`
	Message  string    `json:"message,omitempty"`
}

// SourceDisplay renders the canonical Chinese source label. An empty source
// (module never had a resolvable origin) always renders as 未知.
func SourceDisplay(s Source) string {
	switch s {
	case SourceServer:
		return "服务器响应"
	case SourceCache:
		return "版本缓存"
	case SourceFallback:
		return "本地回退"
	case SourceUnknown:
		return "未知"
	case SourceNone:
		return "未知"
	default:
		return "未知"
	}
}

// StatusDisplay renders the canonical Chinese status label.
func StatusDisplay(s Status) string {
	switch s {
	case StatusPending:
		return "待处理"
	case StatusLoading:
		return "加载中"
	case StatusReady:
		return "已就绪"
	case StatusCached:
		return "缓存命中"
	case StatusDegraded:
		return "本地回退"
	case StatusFailed:
		return "失败"
	default:
		return "未知"
	}
}

// Usable reports whether a settled module state can contribute content to a
// snapshot and unblock its dependents. Degraded fallback counts as usable.
func Usable(s Status) bool {
	return s == StatusReady || s == StatusCached || s == StatusDegraded
}
