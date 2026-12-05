package langpack

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// run is one language-switch plan pinned to a single manifest version.
type run struct {
	id       uint64
	loader   *Loader
	lang     string
	version  string
	manifest *Manifest

	mu    sync.Mutex
	nodes map[string]*node
	cycle map[string]bool
}

// node tracks one module's lifecycle within a run.
type node struct {
	mu      sync.Mutex
	st      ModuleState
	running bool
	done    chan struct{}
}

func newRun(l *Loader, id uint64, lang, version string, m *Manifest) *run {
	return &run{
		id:       id,
		loader:   l,
		lang:     lang,
		version:  version,
		manifest: m,
		nodes:    make(map[string]*node),
		cycle:    make(map[string]bool),
	}
}

func (r *run) node(id string) *node {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := r.nodes[id]
	if n == nil {
		n = &node{st: ModuleState{Lang: r.lang, ModuleID: id, Version: r.version, Status: StatusPending}}
		r.nodes[id] = n
	}
	return n
}

// ensure resolves one module (and recursively its dependencies). Concurrent
// callers for the same module coalesce on the node's done channel.
func (r *run) ensure(ctx context.Context, id string, force bool) ModuleState {
	n := r.node(id)
	n.mu.Lock()
	if !force && Usable(n.st.Status) {
		s := n.st
		n.mu.Unlock()
		return s
	}
	if n.running {
		done := n.done
		n.mu.Unlock()
		select {
		case <-done:
		case <-ctx.Done():
		}
		n.mu.Lock()
		s := n.st
		n.mu.Unlock()
		return s
	}
	n.running = true
	n.done = make(chan struct{})
	n.st.Status = StatusLoading
	if force {
		n.st.Code = ""
		n.st.Message = ""
		n.st.Protected = nil
	}
	n.mu.Unlock()

	r.resolve(ctx, id, n)

	n.mu.Lock()
	s := n.st
	n.running = false
	close(n.done)
	n.mu.Unlock()
	return s
}

func (r *run) emit(typ string, n *node, code, message string) {
	st := n.state()
	r.loader.emit(Event{
		Type: typ, Epoch: r.id, Lang: r.lang, Module: st.ModuleID,
		Version: r.version, Resource: st.Resource, Code: code, Message: message,
	})
}

func (n *node) state() ModuleState {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.st
}

func (r *run) markPending(n *node, code, message string) {
	now := r.loader.now()
	n.mu.Lock()
	n.st.Status = StatusPending
	n.st.Source = SourceNone
	n.st.Code = code
	n.st.Message = message
	n.st.UpdatedAt = now
	n.mu.Unlock()
	r.emit("module-pending", n, code, message)
}

// resolve performs dependency gating, cache lookup, fetch, version verification,
// fallback and protected merge for one module.
func (r *run) resolve(ctx context.Context, id string, n *node) {
	l := r.loader
	desc := r.manifest.Module(id)
	if desc == nil {
		r.markPending(n, CodeNotInManifest, fmt.Sprintf("模块 %q 不在清单 %s 中，加载保持待处理", id, r.version))
		return
	}
	resource := ResolveResource(desc.Resource, r.version, r.lang, id)
	n.mu.Lock()
	n.st.Resource = resource
	n.st.Version = r.version
	n.mu.Unlock()

	if r.cycle[id] {
		r.markPending(n, CodeDepCycle, fmt.Sprintf("模块 %s 处于依赖循环中，未解决的依赖让加载保持待处理", id))
		return
	}
	if strings.TrimSpace(desc.Resource) == "" {
		n.mu.Lock()
		n.st.Status = StatusPending
		n.st.Source = SourceNone // no source -> UI renders 未知
		n.st.Code = CodeNoSource
		n.st.Message = fmt.Sprintf("模块 %s 未配置资源来源，显示为未知", id)
		n.st.UpdatedAt = l.now()
		n.mu.Unlock()
		r.emit("module-pending", n, CodeNoSource, n.state().Message)
		return
	}

	for _, depID := range desc.DependsOn {
		if r.manifest.Module(depID) == nil {
			r.markPending(n, CodeDepUnresolved,
				fmt.Sprintf("依赖模块 %q 未在清单中声明，%s 的加载保持待处理", depID, id))
			return
		}
		dep := r.ensure(ctx, depID, false)
		if !Usable(dep.Status) {
			r.markPending(n, CodeDepUnresolved,
				fmt.Sprintf("依赖 %s 状态为 %s（%s）尚未解决，%s 保持待处理", depID, dep.Status, dep.Code, id))
			return
		}
	}

	if entry, ok := l.cache.Get(r.lang, id, r.version); ok && entry.Pack != nil {
		merged := r.mergeEffective(id, entry.Pack.Strings, entry.Pack.Revision, true)
		n.mu.Lock()
		n.st.Status = StatusCached
		n.st.Source = SourceCache
		n.st.Code = ""
		n.st.Message = ""
		n.st.Revision = entry.Pack.Revision
		n.st.Keys = merged.Strings
		n.st.Protected = merged.Protected
		n.st.UpdatedAt = l.now()
		n.mu.Unlock()
		r.emit("module-cached", n, "", fmt.Sprintf("%s 命中版本缓存 %s（%d 键）", id, r.version, len(merged.Strings)))
		return
	}

	n.mu.Lock()
	n.st.Attempts++
	n.mu.Unlock()

	pack, err := l.fetchModule(ctx, r.lang, id, r.version, resource)
	if err != nil {
		code, msg := errorCodeMessage(err)
		r.settleRemoteFailure(n, id, code, msg)
		return
	}
	if pack.ManifestVersion != r.version {
		r.settleRemoteFailure(n, id, CodeVersionMismatch,
			fmt.Sprintf("响应版本 %q 与同一清单版本 %q 不一致", pack.ManifestVersion, r.version))
		return
	}

	l.cache.Set(r.lang, id, r.version, pack, l.now())
	merged := r.mergeEffective(id, pack.Strings, pack.Revision, true)
	n.mu.Lock()
	n.st.Status = StatusReady
	n.st.Source = SourceServer
	n.st.Code = ""
	n.st.Message = ""
	n.st.Revision = pack.Revision
	n.st.Keys = merged.Strings
	n.st.Protected = merged.Protected
	n.st.UpdatedAt = l.now()
	n.mu.Unlock()
	r.emit("module-ready", n, "", fmt.Sprintf("%s 从 Mock 服务器加载 %s（revision=%d，%d 键）", id, r.version, pack.Revision, len(merged.Strings)))
}

// settleRemoteFailure applies the local fallback first. Fallback content is
// merged with newer unmerged edits so recovery never clobbers them.
func (r *run) settleRemoteFailure(n *node, id, code, msg string) {
	l := r.loader
	fb, fbOK := l.fallback.FallbackModule(r.lang, id)
	if !fbOK {
		n.mu.Lock()
		n.st.Status = StatusFailed
		n.st.Source = SourceServer
		n.st.Code = code
		n.st.Message = msg
		n.st.UpdatedAt = l.now()
		n.mu.Unlock()
		r.emit("module-failed", n, code, fmt.Sprintf("%s 失败且无本地回退：%s", id, msg))
		return
	}
	merged := r.mergeEffectiveWithBase(id, fb.Strings, fb.Revision, nil, 0)
	n.mu.Lock()
	n.st.Status = StatusDegraded
	n.st.Source = SourceFallback
	n.st.Code = code
	n.st.Message = msg
	n.st.Revision = fb.Revision
	n.st.Keys = merged.Strings
	n.st.Protected = merged.Protected
	n.st.UpdatedAt = l.now()
	n.mu.Unlock()
	r.emit("module-fallback", n, code,
		fmt.Sprintf("%s 远端失败（%s），已先用本地回退资源 %s；保护未合并条目 %d 条；可单独重试", id, code, n.st.Resource, len(merged.Protected)))
}

// mergeEffective merges remote/cached strings over the local fallback baseline
// and applies protected unmerged edits.
func (r *run) mergeEffective(id string, incoming map[string]string, incomingRev int64, hasIncoming bool) MergeResult {
	var base map[string]string
	var baseRev int64
	if fb, ok := r.loader.fallback.FallbackModule(r.lang, id); ok {
		base = fb.Strings
		baseRev = fb.Revision
	}
	var inc map[string]string
	var incRev int64
	if hasIncoming {
		inc = incoming
		incRev = incomingRev
	}
	return MergeProtected(base, baseRev, inc, incRev, r.loader.unmerged.For(r.lang, id))
}

// mergeEffectiveWithBase is the failure path: the fallback pack itself is the
// base and there is no verified incoming content.
func (r *run) mergeEffectiveWithBase(id string, base map[string]string, baseRev int64, incoming map[string]string, incomingRev int64) MergeResult {
	return MergeProtected(base, baseRev, incoming, incomingRev, r.loader.unmerged.For(r.lang, id))
}

func (r *run) moduleIDsByStatus(want ...Status) []string {
	wanted := make(map[Status]bool, len(want))
	for _, s := range want {
		wanted[s] = true
	}
	r.mu.Lock()
	ids := make([]string, 0, len(r.nodes))
	for id := range r.nodes {
		ids = append(ids, id)
	}
	r.mu.Unlock()
	var out []string
	for _, id := range ids {
		if wanted[r.node(id).state().Status] {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

func (r *run) failedModuleIDs() []string {
	return r.moduleIDsByStatus(StatusDegraded, StatusFailed)
}

func (r *run) pendingModuleIDs() []string {
	return r.moduleIDsByStatus(StatusPending)
}

// buildSnapshot assembles a fresh dictionary from this run's settled nodes only,
// then returns an immutable snapshot ready for a single atomic commit. No
// content from a previous language run is carried in, which prevents the
// half-old/half-new interface.
func (r *run) buildSnapshot(now time.Time) *Snapshot {
	r.mu.Lock()
	ids := make([]string, 0, len(r.nodes))
	for id := range r.nodes {
		ids = append(ids, id)
	}
	r.mu.Unlock()
	sort.Strings(ids)

	snap := &Snapshot{
		Epoch:       r.id,
		Lang:        r.lang,
		Version:     r.version,
		CommittedAt: now,
		Dict:        make(map[string]string),
		Modules:     make(map[string]*ModuleState),
	}
	protectedSet := make(map[string]struct{})
	for _, id := range ids {
		n := r.node(id)
		n.mu.Lock()
		st := n.st
		keys := make(map[string]string, len(st.Keys))
		for k, v := range st.Keys {
			keys[k] = v
		}
		protected := append([]string{}, st.Protected...)
		n.mu.Unlock()

		cp := st
		cp.Keys = keys
		cp.Protected = protected
		snap.Modules[id] = &cp

		switch st.Status {
		case StatusReady:
			snap.Report.Ready++
		case StatusCached:
			snap.Report.Cached++
		case StatusDegraded:
			snap.Report.Degraded++
			for _, k := range protected {
				protectedSet[k] = struct{}{}
			}
		case StatusFailed:
			snap.Report.Failed++
		case StatusPending:
			snap.Report.Pending++
		case StatusLoading:
			// A run only builds after all ensured calls returned.
		}
		if Usable(st.Status) {
			for k, v := range keys {
				snap.Dict[k] = v
			}
			for _, k := range protected {
				protectedSet[k] = struct{}{}
			}
		}
	}
	for k := range protectedSet {
		snap.Report.ProtectedKeys = append(snap.Report.ProtectedKeys, k)
	}
	sort.Strings(snap.Report.ProtectedKeys)
	return snap
}

// planAnalysis is the result of static dependency analysis.
type planAnalysis struct {
	cycle map[string]bool
}

// analyzePlan detects dependency cycles among the requested closure. Unknown
// dependencies are handled at resolve time (the dependent stays pending).
func analyzePlan(m *Manifest, requested []string) planAnalysis {
	cycle := make(map[string]bool)
	state := make(map[string]int) // 0 unseen, 1 visiting, 2 done
	var stack []string

	var dfs func(id string)
	dfs = func(id string) {
		if state[id] == 2 {
			return
		}
		if state[id] == 1 {
			for i := len(stack) - 1; i >= 0; i-- {
				cycle[stack[i]] = true
				if stack[i] == id {
					break
				}
			}
			cycle[id] = true
			return
		}
		state[id] = 1
		stack = append(stack, id)
		if desc := m.Module(id); desc != nil {
			for _, dep := range desc.DependsOn {
				dfs(dep)
			}
		}
		stack = stack[:len(stack)-1]
		state[id] = 2
	}
	for _, id := range requested {
		dfs(id)
	}
	return planAnalysis{cycle: cycle}
}
