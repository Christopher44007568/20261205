package treetbl

import "time"

// ChangeKind enumerates the edits a draft can carry.
type ChangeKind string

const (
	ChangeAdd    ChangeKind = "add"
	ChangeUpdate ChangeKind = "update"
	ChangeDelete ChangeKind = "delete"
)

// StagedChange is one edit inside a draft.
type StagedChange struct {
	Kind     ChangeKind `json:"kind"`
	Node     Node       `json:"node"`
	ParentID string     `json:"parentId,omitempty"`
	Reparent bool       `json:"reparent,omitempty"`
}

// Stage is explicitly local, uncommitted work. It never mutates the live
// tree until Commit succeeds.
type Stage struct {
	BaseVersion int            `json:"baseVersion"`
	Changes     []StagedChange `json:"changes"`
	CreatedAt   time.Time      `json:"createdAt"`
}

// StageEdit stores a draft. It refuses to overwrite an existing draft so a
// stale local buffer can never masquerade as a newer final submission.
func (s *Store) StageEdit(changes []StagedChange) (*Stage, error) {
	if s.Stage != nil {
		return nil, ErrStageExists
	}
	s.Stage = &Stage{
		BaseVersion: s.Version,
		Changes:     append([]StagedChange(nil), changes...),
		CreatedAt:   time.Now().UTC(),
	}
	return s.Stage, nil
}

// DiscardStage drops the local draft without touching committed data.
func (s *Store) DiscardStage() bool {
	existed := s.Stage != nil
	s.Stage = nil
	return existed
}

// Commit applies the draft only when no concurrent modification happened in
// between. Any failure leaves both the tree and the draft untouched.
func (s *Store) Commit() error {
	if s.Stage == nil {
		return ErrNotFound
	}
	if s.Stage.BaseVersion != s.Version {
		return ErrStaleVersion
	}
	for _, change := range s.Stage.Changes {
		var err error
		switch change.Kind {
		case ChangeAdd:
			err = s.addNode(change.Node)
		case ChangeUpdate:
			err = s.updateNode(change.Node.ID, change.Node.Name, change.ParentID, change.Reparent)
		case ChangeDelete:
			err = s.deleteNode(change.Node.ID)
		default:
			err = ErrInvalidID
		}
		if err != nil {
			return err
		}
	}
	s.Stage = nil
	return nil
}
