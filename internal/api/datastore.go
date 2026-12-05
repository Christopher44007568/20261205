package api

import (
	"fmt"
	"sync"
	"time"

	"uid5-0055/internal/domain"
)

// DataStore is the mutable in-memory copy of the seeded workspace data.
// State-scenario responses never mutate it: switching simulator states only
// changes what the items handler returns, so last-good page data is preserved.
type DataStore struct {
	mu       sync.RWMutex
	items    map[string][]domain.Item
	revision int64
}

// NewDataStore seeds every workspace from domain.Workspaces.
func NewDataStore() *DataStore {
	d := &DataStore{items: make(map[string][]domain.Item), revision: 1}
	for _, ws := range domain.Workspaces() {
		d.items[ws.ID] = append([]domain.Item(nil), ws.Items...)
	}
	return d
}

// Revision is the current data revision (increments on create/import).
func (d *DataStore) Revision() int64 {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.revision
}

// Query filters a copy of the stored items.
func (d *DataStore) Query(ws domain.Workspace, q domain.Query) []domain.Item {
	d.mu.RLock()
	all := append([]domain.Item(nil), d.items[ws.ID]...)
	d.mu.RUnlock()
	return domain.Filter(domain.Workspace{
		ID: ws.ID, Name: ws.Name, StatusOptions: ws.StatusOptions, Items: all,
	}, q)
}

// All returns a copy of all stored items for a workspace.
func (d *DataStore) All(workspaceID string) []domain.Item {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return append([]domain.Item(nil), d.items[workspaceID]...)
}

// CreateInput is the payload for creating an item.
type CreateInput struct {
	Title   string `json:"title"`
	Status  string `json:"status"`
	Owner   string `json:"owner"`
	Summary string `json:"summary"`
}

// Create appends a new item and bumps the revision.
func (d *DataStore) Create(ws domain.Workspace, in CreateInput) domain.Item {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.revision++
	status := in.Status
	if status == "" {
		status = defaultStatus(ws.ID)
	}
	label := statusLabelOf(ws, status)
	owner := in.Owner
	if owner == "" {
		owner = "当前用户"
	}
	now := time.Now().Format("2006-01-02 15:04")
	item := domain.Item{
		ID:          fmt.Sprintf("USR-%d", d.revision+4000),
		Title:       in.Title,
		Status:      status,
		StatusLabel: label,
		Owner:       owner,
		UpdatedAt:   now,
		Tags:        []string{"created-locally"},
		Summary:     in.Summary,
	}
	d.items[ws.ID] = append(d.items[ws.ID], item)
	return item
}

// ImportSample reseeds a workspace from the bundled sample set and returns
// the number of items now stored. It is the "import sample data" next step.
func (d *DataStore) ImportSample(workspaceID string) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, ws := range domain.Workspaces() {
		if ws.ID == workspaceID {
			d.items[workspaceID] = append([]domain.Item(nil), ws.Items...)
			d.revision++
			return len(ws.Items)
		}
	}
	return 0
}

func defaultStatus(workspaceID string) string {
	switch workspaceID {
	case "docs":
		return "design"
	case "tickets":
		return "P2"
	default:
		return "active"
	}
}

func statusLabelOf(ws domain.Workspace, value string) string {
	for _, opt := range ws.StatusOptions {
		if opt.Value == value {
			return opt.Label
		}
	}
	return value
}
