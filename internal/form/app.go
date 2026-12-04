package form

import (
	"fmt"
	"time"
)

// App is the service facade used by HTTP handlers and the ordered test
// runner, guaranteeing both exercise exactly the same logic.
type App struct {
	Store    *Store
	Sessions *SessionManager
	now      func() time.Time
}

// NewApp wires the service layer over a store with the given callback policy.
func NewApp(store *Store, policy StaleCallbackPolicy) *App {
	return &App{
		Store:    store,
		Sessions: NewSessionManager(store, policy),
		now:      time.Now,
	}
}

// AnalysisOnly runs static analysis without opening a session.
func (a *App) AnalysisOnly(d *FormDef) *Analysis { return Analyze(d) }

// OpenForm validates, analyzes and opens a simulation for a saved form.
func (a *App) OpenForm(formID string) (map[string]any, int, string) {
	d, err := a.Store.GetForm(formID)
	if err != nil {
		return nil, 404, err.Error()
	}
	sess, err := a.Sessions.Open(d)
	if err != nil {
		return map[string]any{"blocked": true, "analysis": Analyze(d)},
			422, err.Error()
	}
	sess.Lock()
	defer sess.Unlock()
	return map[string]any{
		"formId":   formID,
		"epoch":    sess.epoch,
		"analysis": sess.Analysis(),
		"view":     sess.Engine().View(),
	}, 200, ""
}

// Edit applies a value change to an open session.
func (a *App) Edit(formID, fieldID string, value any) (map[string]any, int, string) {
	sess, err := a.Sessions.Get(formID)
	if err != nil {
		return nil, 404, err.Error()
	}
	sess.Lock()
	defer sess.Unlock()
	if err := sess.Engine().SetValue(fieldID, value); err != nil {
		return nil, 400, err.Error()
	}
	return map[string]any{"view": sess.Engine().View()}, 200, ""
}

// Restore returns one field to its initial value, preserving history/focus.
func (a *App) Restore(formID, fieldID string) (map[string]any, int, string) {
	sess, err := a.Sessions.Get(formID)
	if err != nil {
		return nil, 404, err.Error()
	}
	sess.Lock()
	defer sess.Unlock()
	if err := sess.Engine().RestoreField(fieldID); err != nil {
		return nil, 400, err.Error()
	}
	return map[string]any{"view": sess.Engine().View()}, 200, ""
}

// Focus moves focus without touching values.
func (a *App) Focus(formID, fieldID string) (map[string]any, int, string) {
	sess, err := a.Sessions.Get(formID)
	if err != nil {
		return nil, 404, err.Error()
	}
	sess.Lock()
	defer sess.Unlock()
	sess.Engine().SetFocus(fieldID)
	return map[string]any{"view": sess.Engine().View()}, 200, ""
}

// GoTo moves the current step if the destination is reachable.
func (a *App) GoTo(formID, stepID string) (map[string]any, int, string) {
	sess, err := a.Sessions.Get(formID)
	if err != nil {
		return nil, 404, err.Error()
	}
	sess.Lock()
	defer sess.Unlock()
	if err := sess.Engine().GoToStep(stepID); err != nil {
		return nil, 400, err.Error()
	}
	return map[string]any{"view": sess.Engine().View()}, 200, ""
}

// CloseForm persists the session snapshot for later re-entry.
func (a *App) CloseForm(formID string) (map[string]any, int, string) {
	snap, err := a.Sessions.Close(formID)
	if err != nil {
		return nil, 404, err.Error()
	}
	return map[string]any{"saved": true, "snapshot": snap}, 200, ""
}

// DeleteForm removes the source object and returns its persisted tombstone.
func (a *App) DeleteForm(formID, reason string) (map[string]any, int, string) {
	stone, err := a.Store.DeleteForm(formID, a.now().UTC().Format(time.RFC3339Nano), reason)
	if err != nil {
		return nil, 500, err.Error()
	}
	if _, err := a.Store.GetForm(formID); err == nil {
		return nil, 500, "deletion was not observed by subsequent read"
	}
	return map[string]any{"deleted": true, "tombstone": stone}, 200, ""
}

// Callback handles a deferred callback; stale ones are discarded or audited.
func (a *App) Callback(formID, callbackID string, epoch int, payload string) (map[string]any, int, string) {
	audit, live := a.Sessions.DeliverCallback(formID, callbackID, epoch, a.now(), payload)
	if live {
		return map[string]any{"stale": false, "applied": true}, 200, ""
	}
	if audit == nil {
		return map[string]any{"stale": true, "applied": false, "outcome": "session_gone"}, 200, ""
	}
	return map[string]any{"stale": true, "applied": false, "audit": audit}, 200, ""
}

// Dispatch maps a TestRequest to the matching service operation.
func (a *App) Dispatch(req TestRequest) (map[string]any, int, string) {
	switch req.Action {
	case "open":
		return a.OpenForm(req.FormID)
	case "edit":
		return a.Edit(req.FormID, req.FieldID, req.Value)
	case "restore":
		return a.Restore(req.FormID, req.FieldID)
	case "focus":
		return a.Focus(req.FormID, req.FieldID)
	case "goto":
		return a.GoTo(req.FormID, req.StepID)
	case "close":
		return a.CloseForm(req.FormID)
	case "delete":
		return a.DeleteForm(req.FormID, req.Reason)
	case "callback":
		return a.Callback(req.FormID, req.CallbackID, req.Epoch, req.Payload)
	case "audits":
		return map[string]any{"audits": a.Sessions.Audits(req.FormID)}, 200, ""
	case "view":
		return a.view(req.FormID)
	default:
		return nil, 400, fmt.Sprintf("unknown action %q", req.Action)
	}
}

func (a *App) view(formID string) (map[string]any, int, string) {
	sess, err := a.Sessions.Get(formID)
	if err != nil {
		return nil, 404, err.Error()
	}
	sess.Lock()
	defer sess.Unlock()
	return map[string]any{"view": sess.Engine().View()}, 200, ""
}
