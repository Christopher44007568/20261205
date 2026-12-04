package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"localnumber/internal/number"
	"localnumber/internal/task"
)

// parseV1Response is the first-version envelope.
type parseV1Response struct {
	OK         bool               `json:"ok"`
	APIVersion string             `json:"api_version"`
	Locale     string             `json:"locale"`
	RawInput   string             `json:"raw_input"`
	Internal   number.Decimal     `json:"internal_value"`
	Formatted  string             `json:"formatted"`
	Empty      bool               `json:"empty"`
	ElapsedMS  int64              `json:"elapsed_ms"`
	Error      *number.ParseError `json:"error,omitempty"`
}

// parseV2Response adds evidence, steps and locale-switch candidates.
type parseV2Response struct {
	OK         bool               `json:"ok"`
	APIVersion string             `json:"api_version"`
	Locale     string             `json:"locale"`
	RawInput   string             `json:"raw_input"`
	Internal   number.Decimal     `json:"internal_value"`
	Formatted  string             `json:"formatted"`
	Empty      bool               `json:"empty"`
	IsPercent  bool               `json:"is_percent"`
	Negative   bool               `json:"negative"`
	Tokens     []number.Token     `json:"evidence"`
	Steps      []number.Step      `json:"steps"`
	Candidates []number.Candidate `json:"candidates"`
	ElapsedMS  int64              `json:"elapsed_ms"`
	Error      *number.ParseError `json:"error,omitempty"`
}

func (s *Service) handleParseV1(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody(w, r)
	if !ok {
		return
	}
	start := time.Now()
	result, parseErr := number.Parse(req.Input, req.Locale)
	elapsed := time.Since(start).Milliseconds()

	if parseErr != nil {
		if pe, ok := parseErr.(*number.ParseError); ok && pe.Code != number.ErrEmpty {
			writeParseError(w, pe, http.StatusUnprocessableEntity)
			return
		}
	}

	resp := parseV1Response{
		OK:         result.OK,
		APIVersion: "v1",
		Locale:     req.Locale,
		RawInput:   req.Input,
		Internal:   result.Value,
		Formatted:  result.Formatted,
		Empty:      result.Empty,
		ElapsedMS:  elapsed,
		Error:      result.Error,
	}
	status := http.StatusOK
	if result.Empty {
		status = http.StatusOK
	}
	writeJSON(w, status, resp)
}

func (s *Service) handleParseV2(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody(w, r)
	if !ok {
		return
	}
	start := time.Now()
	active, candidates, evalErr := number.Evaluate(req.Input, req.Locale)
	elapsed := time.Since(start).Milliseconds()

	if evalErr != nil {
		if pe, isParse := evalErr.(*number.ParseError); isParse {
			status := http.StatusUnprocessableEntity
			if pe.Code == number.ErrUnknownLocale {
				status = http.StatusBadRequest
			}
			writeParseError(w, pe, status)
			return
		}
		writeJSON(w, http.StatusBadRequest, apiError{OK: false, Code: "BAD_REQUEST", Message: evalErr.Error()})
		return
	}

	if !active.OK && active.Error != nil && active.Error.Code != number.ErrEmpty {
		writeParseError(w, active.Error, http.StatusUnprocessableEntity)
		return
	}

	resp := parseV2Response{
		OK:         active.OK,
		APIVersion: "v2",
		Locale:     req.Locale,
		RawInput:   req.Input,
		Internal:   active.Value,
		Formatted:  active.Formatted,
		Empty:      active.Empty,
		IsPercent:  active.IsPercent,
		Negative:   active.Negative,
		Tokens:     active.Tokens,
		Steps:      active.Steps,
		Candidates: candidates,
		ElapsedMS:  elapsed,
		Error:      active.Error,
	}
	writeJSON(w, http.StatusOK, resp)
}

// taskEnvelope wraps a managed task snapshot with parse-specific context.
type taskEnvelope struct {
	TaskID     int64       `json:"task_id"`
	Generation int64       `json:"generation"`
	Status     task.Status `json:"status"`
	Archived   bool        `json:"archived"`
	ElapsedMS  int64       `json:"elapsed_ms"`
	Result     any         `json:"result,omitempty"`
	Error      string      `json:"error,omitempty"`
}

func (s *Service) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody(w, r)
	if !ok {
		return
	}
	input, locale := req.Input, req.Locale
	id := s.Manager.Submit(func(ctx context.Context) (any, error) {
		// Keep the parsing work cancellation-aware: if the task is canceled,
		// do not bother preparing the result.
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		result, err := number.Parse(input, locale)
		if err != nil {
			return result, err
		}
		return result, nil
	})
	snapshot, _ := s.Manager.Get(id)
	writeJSON(w, http.StatusAccepted, toEnvelope(snapshot))
}

func (s *Service) handleTask(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/v2/tasks/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeJSON(w, http.StatusNotFound, apiError{OK: false, Code: "NOT_FOUND", Message: "task id required"})
		return
	}
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, apiError{OK: false, Code: "BAD_REQUEST", Message: "invalid task id"})
		return
	}

	action := ""
	if len(parts) > 1 {
		action = parts[1]
	}

	switch {
	case r.Method == http.MethodGet && action == "":
		snapshot, getErr := s.Manager.Get(id)
		if getErr != nil {
			writeJSON(w, http.StatusNotFound, apiError{OK: false, Code: "NOT_FOUND", Message: getErr.Error()})
			return
		}
		writeJSON(w, http.StatusOK, toEnvelope(snapshot))
	case r.Method == http.MethodPost && action == "cancel":
		snapshot, cancelErr := s.Manager.Cancel(id)
		if cancelErr != nil {
			if errors.Is(cancelErr, task.ErrFinished) {
				writeJSON(w, http.StatusConflict, apiError{OK: false, Code: "TASK_FINISHED", Message: cancelErr.Error()})
				return
			}
			writeJSON(w, http.StatusNotFound, apiError{OK: false, Code: "NOT_FOUND", Message: cancelErr.Error()})
			return
		}
		writeJSON(w, http.StatusOK, toEnvelope(snapshot))
	case r.Method == http.MethodPost && action == "confirm":
		var body struct {
			Generation int64 `json:"generation"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		snapshot, confirmErr := s.Manager.Confirm(id, body.Generation)
		if confirmErr != nil {
			writeJSON(w, http.StatusConflict, apiError{OK: false, Code: "STALE_REQUEST", Message: confirmErr.Error()})
			return
		}
		writeJSON(w, http.StatusOK, toEnvelope(snapshot))
	default:
		writeJSON(w, http.StatusMethodNotAllowed, apiError{OK: false, Code: "METHOD_NOT_ALLOWED", Message: "unsupported task action"})
	}
}

func toEnvelope(s task.Snapshot) taskEnvelope {
	return taskEnvelope{
		TaskID:     s.ID,
		Generation: s.Generation,
		Status:     s.Status,
		Archived:   s.Archived,
		ElapsedMS:  s.ElapsedMS,
		Result:     s.Result,
		Error:      s.Error,
	}
}
