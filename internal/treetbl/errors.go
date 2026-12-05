package treetbl

import "errors"

// Domain errors surfaced by the store.
var (
	ErrInvalidID     = errors.New("node id is required")
	ErrDuplicateID   = errors.New("node or batch id already exists")
	ErrUnknownParent = errors.New("parent node does not exist")
	ErrNotFound      = errors.New("node or batch not found")
	ErrCycle         = errors.New("reparent would create a cycle")
	ErrStaleVersion  = errors.New("data changed since it was loaded")
	ErrStageExists   = errors.New("a staged change is already pending")
)
