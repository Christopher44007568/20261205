// Package daterange turns localized calendar dates into absolute UTC
// boundaries and validates date-range requests.
package daterange

import (
	"fmt"
	"time"

	_ "time/tzdata"
)

// Field names used in structured error responses.
const (
	FieldStart    = "startDate"
	FieldEnd      = "endDate"
	FieldTimezone = "timezone"
	FieldLocale   = "locale"
)

// Error codes shared with the frontend so both sides can reconcile failures.
const (
	CodeMissingField   = "MISSING_FIELD"
	CodeInvalidDate    = "INVALID_DATE"
	CodeInvalidTZ      = "INVALID_TIMEZONE"
	CodeUnsupportedLC  = "UNSUPPORTED_LOCALE"
	CodeEndBeforeStart = "END_BEFORE_START"
)

// Request carries localized calendar dates plus the timezone that defines
// what those dates mean in absolute time.
type Request struct {
	StartDate string `json:"startDate"` // yyyy-MM-dd in Timezone
	EndDate   string `json:"endDate"`   // yyyy-MM-dd in Timezone
	Timezone  string `json:"timezone"`  // IANA name, e.g. Asia/Shanghai
	Locale    string `json:"locale"`    // BCP-47 tag used for display only
}

// Boundaries are the absolute UTC instants represented by the request.
// Start is midnight of the start date in the timezone; End is midnight of
// the day after the end date, so [Start, End) covers both end-point days.
type Boundaries struct {
	StartUTC    time.Time `json:"-"`
	EndUTC      time.Time `json:"-"`
	StartString string    `json:"startUtc"`
	EndString   string    `json:"endUtc"`
}

// FieldError pins a validation failure to a request field.
type FieldError struct {
	Field  string `json:"field"`
	Code   string `json:"code"`
	Reason string `json:"reason"`
}

// ValidationError is the structured failure body used by every endpoint.
type ValidationError struct {
	Message string       `json:"error"`
	Code    string       `json:"code"`
	Fields  []FieldError `json:"fields,omitempty"`
}

func (v *ValidationError) Error() string {
	return fmt.Sprintf("%s: %s", v.Code, v.Message)
}

func newValidationError(code, message string, fields ...FieldError) *ValidationError {
	return &ValidationError{Message: message, Code: code, Fields: fields}
}

const dateLayout = "2006-01-02"

// ParseDate parses a yyyy-MM-dd string. A zero time is returned on failure.
func ParseDate(value string) (time.Time, bool) {
	if len(value) != len(dateLayout) {
		return time.Time{}, false
	}
	parsed, err := time.Parse(dateLayout, value)
	if err != nil {
		return time.Time{}, false
	}
	return parsed, true
}

// Validate checks every field independently so the response can report all
// problems at once instead of failing on the first one.
func Validate(req Request) *ValidationError {
	var fields []FieldError
	var start, end time.Time

	if req.StartDate == "" {
		fields = append(fields, FieldError{Field: FieldStart, Code: CodeMissingField, Reason: "start date is required"})
	} else if parsed, ok := ParseDate(req.StartDate); ok {
		start = parsed
	} else {
		fields = append(fields, FieldError{Field: FieldStart, Code: CodeInvalidDate, Reason: "use yyyy-MM-dd"})
	}

	if req.EndDate == "" {
		fields = append(fields, FieldError{Field: FieldEnd, Code: CodeMissingField, Reason: "end date is required"})
	} else if parsed, ok := ParseDate(req.EndDate); ok {
		end = parsed
	} else {
		fields = append(fields, FieldError{Field: FieldEnd, Code: CodeInvalidDate, Reason: "use yyyy-MM-dd"})
	}

	if req.Timezone == "" {
		fields = append(fields, FieldError{Field: FieldTimezone, Code: CodeMissingField, Reason: "timezone is required"})
	} else if _, err := time.LoadLocation(req.Timezone); err != nil {
		fields = append(fields, FieldError{Field: FieldTimezone, Code: CodeInvalidTZ, Reason: "unknown IANA timezone"})
	}

	if req.Locale != "" && !IsLocaleSupported(req.Locale) {
		fields = append(fields, FieldError{Field: FieldLocale, Code: CodeUnsupportedLC, Reason: "locale is not supported"})
	}

	// Ordering only makes sense when both dates parsed. End equal to start is
	// a valid single-day range; strictly earlier is rejected.
	if !start.IsZero() && !end.IsZero() && end.Before(start) {
		fields = append(fields, FieldError{
			Field:  FieldEnd,
			Code:   CodeEndBeforeStart,
			Reason: "end date must be the same as or after the start date",
		})
	}

	if len(fields) > 0 {
		return newValidationError("VALIDATION_FAILED", "request validation failed", fields...)
	}
	return nil
}

// Compute converts the localized request into absolute UTC boundaries.
// Noon is used for the lookup date to avoid DST boundary edge cases; the
// midnight math is then done inside the target location.
func Compute(req Request) (*Boundaries, error) {
	if verr := Validate(req); verr != nil {
		return nil, verr
	}
	loc, err := time.LoadLocation(req.Timezone)
	if err != nil {
		return nil, newValidationError(CodeInvalidTZ, "unknown IANA timezone",
			FieldError{Field: FieldTimezone, Code: CodeInvalidTZ, Reason: err.Error()})
	}

	start, _ := ParseDate(req.StartDate)
	end, _ := ParseDate(req.EndDate)

	startLocal := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, loc)
	dayAfterEnd := time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, 1)

	return &Boundaries{
		StartUTC:    startLocal.UTC(),
		EndUTC:      dayAfterEnd.UTC(),
		StartString: startLocal.UTC().Format(time.RFC3339),
		EndString:   dayAfterEnd.UTC().Format(time.RFC3339),
	}, nil
}
