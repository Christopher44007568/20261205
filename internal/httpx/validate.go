package httpx

import (
	"regexp"
	"strings"
	"sync"

	"uid5-0030/internal/model"
	"uid5-0030/internal/region"
)

// Validator validates draft addresses against a regional format.
// Compiled postal patterns are cached so repeated checks reuse work; only the
// affected postal field is recomputed when its rule changes.
type Validator struct {
	mu       sync.RWMutex
	patterns map[string]*regexp.Regexp
}

func NewValidator() *Validator {
	return &Validator{patterns: make(map[string]*regexp.Regexp)}
}

func (v *Validator) postalRegex(rule model.PostalRule) *regexp.Regexp {
	v.mu.RLock()
	re, ok := v.patterns[rule.Pattern]
	v.mu.RUnlock()
	if ok {
		return re
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if re, ok = v.patterns[rule.Pattern]; ok {
		return re
	}
	re = regexp.MustCompile(rule.Pattern)
	v.patterns[rule.Pattern] = re
	return re
}

// CheckPostal validates only the postal field.
func (v *Validator) CheckPostal(format model.RegionFormat, value string) (valid bool, message string) {
	rule := format.Postal
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		if rule.Required {
			return false, "postal code is required"
		}
		return true, ""
	}
	if rule.MaxLength > 0 && len(trimmed) > rule.MaxLength {
		return false, "postal code is too long"
	}
	if !v.postalRegex(rule).MatchString(trimmed) {
		return false, "postal code does not match the local format"
	}
	return true, ""
}

// Validate checks required fields and the postal rule for one region.
func (v *Validator) Validate(regionCode string, values map[string]string) model.ValidateResponse {
	format, err := region.ByCode(regionCode)
	if err != nil {
		return model.ValidateResponse{Valid: false, Errors: []model.FieldError{{Key: "region", Message: err.Error()}}}
	}
	var errs []model.FieldError
	for _, field := range format.Fields {
		raw := strings.TrimSpace(values[field.Key])
		if field.Required && raw == "" {
			// Never invent a default: a missing required field is an error.
			errs = append(errs, model.FieldError{Key: field.Key, Message: "this field is required"})
		}
	}
	if valid, msg := v.CheckPostal(format, values[format.Postal.Key]); !valid {
		errs = append(errs, model.FieldError{Key: format.Postal.Key, Message: msg})
	}
	return model.ValidateResponse{Valid: len(errs) == 0, Errors: errs}
}
