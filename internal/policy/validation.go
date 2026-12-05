package policy

import (
	"fmt"
	"strings"
)

const (
	minWidth    = 1
	maxWidth    = 12
	minOffset   = -4
	maxOffset   = 16
	minOpacity  = 0
	maxOpacity  = 100
	minContrast = 1.0
	maxContrast = 21.0
)

var validStyles = map[string]bool{
	"solid":  true,
	"dashed": true,
	"dotted": true,
	"double": true,
}

// Validate verifies the whole policy and returns every detected issue. It does
// not mutate the policy.
func Validate(p Policy) []Issue {
	var issues []Issue
	if strings.TrimSpace(p.Name) == "" {
		issues = append(issues, Issue{Path: "name", Code: "required", Message: "policy name must not be empty"})
	}
	if p.Version < 1 {
		issues = append(issues, Issue{Path: "version", Code: "range", Message: "version must be >= 1"})
	}
	rings := map[string]Ring{
		"default":      p.Default,
		"keyboard":     p.Keyboard,
		"mouse":        p.Mouse,
		"touch":        p.Touch,
		"highContrast": p.HighContrast,
	}
	// Fixed iteration order keeps issue ordering deterministic.
	for _, name := range []string{"default", "keyboard", "mouse", "touch", "highContrast"} {
		issues = append(issues, validateRing(name, rings[name])...)
	}
	return issues
}

func validateRing(path string, r Ring) []Issue {
	var issues []Issue
	if !isHexColor(r.Color) {
		issues = append(issues, Issue{
			Path: path + ".color", Code: "format",
			Message: fmt.Sprintf("color %q must be #rgb or #rrggbb hex", r.Color),
		})
	}
	if r.Width < minWidth || r.Width > maxWidth {
		issues = append(issues, rangeIssue(path+".width", minWidth, maxWidth, r.Width))
	}
	if r.Offset < minOffset || r.Offset > maxOffset {
		issues = append(issues, rangeIssue(path+".offset", minOffset, maxOffset, r.Offset))
	}
	if r.Opacity < minOpacity || r.Opacity > maxOpacity {
		issues = append(issues, rangeIssue(path+".opacity", minOpacity, maxOpacity, r.Opacity))
	}
	if r.ContrastMin < minContrast || r.ContrastMin > maxContrast {
		issues = append(issues, Issue{
			Path: path + ".contrastMin", Code: "range",
			Message: fmt.Sprintf("contrastMin must be between %.1f and %.1f", minContrast, maxContrast),
		})
	}
	if !validStyles[r.Style] {
		issues = append(issues, Issue{
			Path: path + ".style", Code: "enum",
			Message: "style must be one of solid, dashed, dotted, double",
		})
	}
	return issues
}

func rangeIssue(path string, min, max, got int) Issue {
	return Issue{
		Path: path, Code: "range",
		Message: fmt.Sprintf("%s must be between %d and %d, got %d", path, min, max, got),
	}
}

func isHexColor(c string) bool {
	if !strings.HasPrefix(c, "#") {
		return false
	}
	digits := c[1:]
	if len(digits) != 3 && len(digits) != 6 {
		return false
	}
	for _, ch := range digits {
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')) {
			return false
		}
	}
	return true
}
