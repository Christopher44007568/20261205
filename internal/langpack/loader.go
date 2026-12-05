package langpack

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// Sentinel errors for callers.
var (
	ErrNoManifest = errors.New("langpack: manifest not loaded; call LoadManifest first")
	ErrNoRun      = errors.New("langpack: no load run yet; call SwitchLanguage first")
)

// Options configures a Loader. All fields except BaseURL are optional.
type Options struct {
	BaseURL  string
	Fetcher  Fetcher
	Cache    *VersionedCache
	Fallback FallbackProvider
	Unmerged *UnmergedStore
	Now      func() time.Time
	OnEvent  func(Event)
}

// Loader orchestrates manifest-pinned, dependency-aware module loads with
// caching, atomic snapshots and per-module retry. It is safe for concurrent
// use; a newer SwitchLanguage supersedes older runs at commit time.
type Loader struct {
	baseURL  string
	fetcher  Fetcher
	cache    *VersionedCache
	fallback FallbackProvider
	unmerged *UnmergedStore
	now      func() time.Time
	onEvent  func(Event)

	mu          sync.Mutex
	manifest    *Manifest
	epoch       uint64
	latestRun   *run
	active      *Snapshot
	listenerSeq uint64
	listeners   map[uint64]func(*Snapshot)
	inflight    map[string]*inflightCall
	requested   map[string][]string
}

type inflightCall struct {
	done chan struct{}
	pack *ModulePack
	err  error
}

// NewLoader builds a Loader with stdlib defaults.
func NewLoader(opts Options) *Loader {
	if opts.Fetcher == nil {
		opts.Fetcher = NewHTTPFetcher()
	}
	if opts.Cache == nil {
		opts.Cache = NewVersionedCache()
	}
	if opts.Fallback == nil {
		opts.Fallback = MapFallback{}
	}
	if opts.Unmerged == nil {
		opts.Unmerged = NewUnmergedStore()
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Loader{
		baseURL:   strings.TrimRight(opts.BaseURL, "/"),
		fetcher:   opts.Fetcher,
		cache:     opts.Cache,
		fallback:  opts.Fallback,
		unmerged:  opts.Unmerged,
		now:       opts.Now,
		onEvent:   opts.OnEvent,
		inflight:  make(map[string]*inflightCall),
		requested: make(map[string][]string),
		listeners: make(map[uint64]func(*Snapshot)),
	}
}

// Cache exposes the versioned cache (stats/invalidation).
func (l *Loader) Cache() *VersionedCache { return l.cache }

// Unmerged exposes the protected local-unmerged store.
func (l *Loader) Unmerged() *UnmergedStore { return l.unmerged }

func (l *Loader) emit(ev Event) {
	if ev.Time.IsZero() {
		ev.Time = l.now()
	}
	if l.onEvent != nil {
		l.onEvent(ev)
	}
}

// Manifest returns the current pinned manifest (may be nil).
func (l *Loader) Manifest() *Manifest {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.manifest
}

// ManifestVersion returns the current manifest version.
func (l *Loader) ManifestVersion() string {
	m := l.Manifest()
	if m == nil {
		return ""
	}
	return m.Version
}

// Active returns the last atomically committed snapshot.
func (l *Loader) Active() *Snapshot {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.active
}

// Subscribe registers a snapshot listener invoked after every committed swap.
// The returned function unsubscribes.
func (l *Loader) Subscribe(fn func(*Snapshot)) func() {
	l.mu.Lock()
	l.listenerSeq++
	id := l.listenerSeq
	l.listeners[id] = fn
	l.mu.Unlock()
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		delete(l.listeners, id)
	}
}

// LoadManifest fetches and validates a manifest. version may be empty to use
// the server default (latest).
func (l *Loader) LoadManifest(ctx context.Context, version string) (*Manifest, error) {
	req := Request{
		URL:      ManifestURL(l.baseURL, version),
		Resource: "api/manifest",
		Kind:     "manifest",
		Version:  version,
	}
	resp, err := l.fetcher.Fetch(ctx, req)
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(resp.Body, &m); err != nil {
		return nil, &FetchError{Code: CodeBadManifest, Resource: req.Resource, Message: err.Error()}
	}
	if m.Version == "" {
		return nil, &FetchError{Code: CodeBadManifest, Resource: req.Resource, Message: "manifest is missing version"}
	}
	if len(m.Modules) == 0 {
		return nil, &FetchError{Code: CodeBadManifest, Resource: req.Resource, Message: "manifest has no modules"}
	}
	l.mu.Lock()
	l.manifest = &m
	l.mu.Unlock()
	l.emit(Event{Type: "manifest", Version: m.Version, Message: fmt.Sprintf("manifest %s loaded with %d modules", m.Version, len(m.Modules))})
	return &m, nil
}

// SwitchManifestVersion loads a manifest version, invalidates cache entries of
// the previous version, then performs an atomic language switch pinned to the
// new single manifest version.
func (l *Loader) SwitchManifestVersion(ctx context.Context, version, lang string, ids []string) (*Snapshot, error) {
	oldVersion := l.ManifestVersion()
	m, err := l.LoadManifest(ctx, version)
	if err != nil {
		return nil, err
	}
	if oldVersion != "" && oldVersion != m.Version {
		removed := l.cache.InvalidateVersion(oldVersion)
		l.emit(Event{
			Type: "cache-invalidate", Version: oldVersion, Code: "VERSION_UPDATED",
			Message: fmt.Sprintf("manifest version updated %s -> %s; invalidated %d old cached module(s)", oldVersion, m.Version, removed),
		})
	}
	return l.SwitchLanguage(ctx, lang, ids)
}

// LoadModules loads additional on-demand modules for lang, unioning them with
// the previously requested set. Already cached modules are served from cache.
func (l *Loader) LoadModules(ctx context.Context, lang string, ids []string) (*Snapshot, error) {
	l.mu.Lock()
	prev := append([]string{}, l.requested[lang]...)
	l.mu.Unlock()
	return l.SwitchLanguage(ctx, lang, unionStrings(prev, ids))
}

func unionStrings(a, b []string) []string {
	seen := make(map[string]bool)
	out := make([]string, 0, len(a)+len(b))
	for _, s := range append(append([]string{}, a...), b...) {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func defaultRequested(m *Manifest) []string {
	var ids []string
	for _, mod := range m.Modules {
		if mod.Required && mod.Resource != "" {
			ids = append(ids, mod.ID)
		}
	}
	return ids
}

// SwitchLanguage runs a fresh plan for lang pinned to the current manifest
// version. All modules of the switch share that one version; the new snapshot
// is committed as a single swap. Concurrent switches are serialized by epoch:
// only the newest run commits.
func (l *Loader) SwitchLanguage(ctx context.Context, lang string, ids []string) (*Snapshot, error) {
	l.mu.Lock()
	m := l.manifest
	if m == nil {
		l.mu.Unlock()
		return nil, ErrNoManifest
	}
	l.epoch++
	seq := l.epoch
	run := newRun(l, seq, lang, m.Version, m)
	l.latestRun = run
	if len(ids) == 0 {
		ids = defaultRequested(m)
	}
	l.requested[lang] = append([]string{}, ids...)
	l.mu.Unlock()

	l.emit(Event{
		Type: "switch-start", Epoch: seq, Lang: lang, Version: m.Version,
		Message: fmt.Sprintf("switch to %s pinned at manifest %s (%d requested module(s))", lang, m.Version, len(ids)),
	})

	plan := analyzePlan(m, ids)
	run.cycle = plan.cycle

	var wg sync.WaitGroup
	for _, id := range ids {
		if id == "" {
			continue
		}
		wg.Add(1)
		go func(moduleID string) {
			defer wg.Done()
			run.ensure(ctx, moduleID, false)
		}(id)
	}
	wg.Wait()
	return l.commitRun(run, seq)
}

// RetryFailed re-requests only the degraded/failed modules of the latest run
// (user-initiated retry). It then re-evaluates pending dependents that may
// have become unblocked. Successful modules and cache hits are not requested.
func (l *Loader) RetryFailed(ctx context.Context) (*Snapshot, error) {
	l.mu.Lock()
	run := l.latestRun
	l.mu.Unlock()
	if run == nil {
		return nil, ErrNoRun
	}
	targets := run.failedModuleIDs()
	sort.Strings(targets)
	l.emit(Event{
		Type: "retry-start", Lang: run.lang, Version: run.version, Module: strings.Join(targets, ","),
		Message: fmt.Sprintf("user retry requests only %d failed/degraded module(s): %s", len(targets), strings.Join(targets, ", ")),
	})
	return l.retryTargets(ctx, run, targets)
}

// RetryModule retries exactly one failed/degraded module (per-row retry).
// Only that module is requested over the network; pending dependents are then
// re-evaluated.
func (l *Loader) RetryModule(ctx context.Context, id string) (*Snapshot, error) {
	l.mu.Lock()
	run := l.latestRun
	l.mu.Unlock()
	if run == nil {
		return nil, ErrNoRun
	}
	n := run.node(id)
	st := n.state()
	if st.Status != StatusDegraded && st.Status != StatusFailed {
		return l.Active(), nil
	}
	l.emit(Event{
		Type: "retry-start", Lang: run.lang, Version: run.version, Module: id,
		Message: fmt.Sprintf("user retry requests only module %s", id),
	})
	return l.retryTargets(ctx, run, []string{id})
}

func (l *Loader) retryTargets(ctx context.Context, run *run, targets []string) (*Snapshot, error) {
	var wg sync.WaitGroup
	for _, id := range targets {
		wg.Add(1)
		go func(moduleID string) {
			defer wg.Done()
			run.ensure(ctx, moduleID, true)
		}(id)
	}
	wg.Wait()

	for _, id := range run.pendingModuleIDs() {
		run.ensure(ctx, id, false)
	}
	return l.commitRun(run, run.id)
}

func (l *Loader) commitRun(run *run, seq uint64) (*Snapshot, error) {
	snap := run.buildSnapshot(l.now())
	l.mu.Lock()
	committed := l.latestRun == run
	if committed {
		l.active = snap
	}
	listeners := make([]func(*Snapshot), 0, len(l.listeners))
	for _, fn := range l.listeners {
		listeners = append(listeners, fn)
	}
	l.mu.Unlock()

	if committed {
		for _, fn := range listeners {
			fn(snap)
		}
		l.emit(Event{
			Type: "commit", Epoch: seq, Lang: snap.Lang, Version: snap.Version,
			Message: fmt.Sprintf("atomic commit #%d for %s@%s: %d keys | ready=%d cached=%d fallback=%d failed=%d pending=%d",
				seq, snap.Lang, snap.Version, len(snap.Dict), snap.Report.Ready, snap.Report.Cached,
				snap.Report.Degraded, snap.Report.Failed, snap.Report.Pending),
		})
	} else {
		l.emit(Event{
			Type: "commit-superseded", Epoch: seq, Lang: snap.Lang, Version: snap.Version,
			Message: "run superseded by a newer switch; its snapshot was not committed",
		})
	}
	return snap, nil
}

// fetchModule coalesces concurrent requests for the same version/lang/module
// across runs (singleflight).
func (l *Loader) fetchModule(ctx context.Context, lang, moduleID, version, resource string) (*ModulePack, error) {
	key := version + "\x00" + lang + "\x00" + moduleID
	l.mu.Lock()
	if call, ok := l.inflight[key]; ok {
		l.mu.Unlock()
		select {
		case <-call.done:
			return call.pack, call.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	call := &inflightCall{done: make(chan struct{})}
	l.inflight[key] = call
	l.mu.Unlock()

	pack, err := l.doFetch(ctx, lang, moduleID, version, resource)

	l.mu.Lock()
	delete(l.inflight, key)
	call.pack = pack
	call.err = err
	close(call.done)
	l.mu.Unlock()
	return pack, err
}

func (l *Loader) doFetch(ctx context.Context, lang, moduleID, version, resource string) (*ModulePack, error) {
	req := Request{
		URL:      l.baseURL + "/" + strings.TrimLeft(resource, "/"),
		Resource: resource,
		Lang:     lang,
		Module:   moduleID,
		Version:  version,
		Kind:     "module",
	}
	resp, err := l.fetcher.Fetch(ctx, req)
	if err != nil {
		return nil, err
	}
	var pack ModulePack
	if err := json.Unmarshal(resp.Body, &pack); err != nil {
		return nil, &FetchError{Code: CodeFetchFailed, Resource: resource, Status: resp.StatusCode, Message: "invalid module JSON: " + err.Error()}
	}
	if pack.Resource == "" {
		pack.Resource = resource
	}
	return &pack, nil
}

func errorCodeMessage(err error) (code, message string) {
	var fe *FetchError
	if errors.As(err, &fe) {
		return fe.Code, fe.Message
	}
	return CodeFetchFailed, err.Error()
}
