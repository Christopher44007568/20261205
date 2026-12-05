package density

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// persisted is the on-disk recovery record.
type persisted struct {
	State     State             `json:"state"`
	Deps      map[string]bool   `json:"deps"`
	Changes   []*Change         `json:"changes"`
	Snapshots []Snapshot        `json:"snapshots"`
	IDSeq     int64             `json:"idSeq"`
	ClientIDs map[string]string `json:"clientIds,omitempty"`
}

func (r *Regulator) load(dataDir string) error {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dataDir, "density-regulator.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var p persisted
	if err := json.Unmarshal(raw, &p); err != nil {
		return err
	}
	r.state = p.State
	if p.Deps != nil {
		r.deps = cloneDeps(p.Deps)
	}
	r.snapshots = p.Snapshots
	if len(r.snapshots) == 0 {
		r.snapshots = []Snapshot{{Revision: 0, Seq: 0, ChangeID: "init", State: r.state, At: r.state.UpdatedAt}}
	}
	r.idSeq = p.IDSeq
	r.clientIDs = p.ClientIDs
	if r.clientIDs == nil {
		r.clientIDs = map[string]string{}
	}
	for _, ch := range p.Changes {
		r.changes[ch.ID] = ch
		r.order = append(r.order, ch)
		if ch.Status == StatusPending {
			r.queue = append(r.queue, ch)
		}
	}
	return nil
}

// persistLocked atomically writes the recovery record. Caller holds mu.
func (r *Regulator) persistLocked() {
	if r.dataFile == "" {
		return
	}
	p := persisted{
		State:     r.state,
		Deps:      r.deps,
		Changes:   r.order,
		Snapshots: r.snapshots,
		IDSeq:     r.idSeq,
		ClientIDs: r.clientIDs,
	}
	raw, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return
	}
	tmp := r.dataFile + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, r.dataFile)
}
