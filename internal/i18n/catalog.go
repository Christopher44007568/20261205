// Package i18n defines code-and-parameter error localization.
//
// Errors never carry pre-concatenated human-readable strings: an error is a
// stable Code plus a structured Params map. A Catalog resolves the code to a
// localized template and interpolates the parameters at presentation time.
package i18n

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Code is a stable, locale-independent error identifier, e.g.
// "validation.email" or "catalog.unknown_code".
type Code string

// Params are the structured arguments attached to an error code. They are
// stored and transported separately from the code so switching language only
// changes message rendering, never the error identity or its arguments.
type Params map[string]any

// Catalog is one locale's message table together with its schema version.
type Catalog struct {
	Locale         string          `json:"locale"`
	SchemaVersion  string          `json:"schema_version"`
	FallbackLocale string          `json:"fallback_locale,omitempty"`
	Messages       map[Code]string `json:"messages"`

	// parsed is the validated schema version; populated by ParseCatalog.
	parsedVersion Version
}

// Schema returns the parsed schema version.
func (c *Catalog) Schema() (Version, error) {
	if c == nil {
		return Version{}, fmt.Errorf("i18n: nil catalog")
	}
	if c.parsedVersion.Major == 0 && c.parsedVersion.Minor == 0 && c.parsedVersion.Patch == 0 && c.SchemaVersion != "" {
		parsed, err := ParseVersion(c.SchemaVersion)
		if err != nil {
			return Version{}, err
		}
		c.parsedVersion = parsed
	}
	return c.parsedVersion, nil
}

// Lookup returns the raw template for code.
func (c *Catalog) Lookup(code Code) (string, bool) {
	if c == nil || c.Messages == nil {
		return "", false
	}
	template, ok := c.Messages[code]
	return template, ok
}

// SupportedLocales are the three languages covered by the bundled catalogs.
var SupportedLocales = []string{"zh-CN", "en-US", "ja-JP"}

// NormalizeLocale maps common locale aliases to a supported canonical locale.
// Unknown locales resolve to "en-US" as the diagnostics-friendly default.
func NormalizeLocale(locale string) string {
	normalized := strings.ReplaceAll(strings.TrimSpace(locale), "_", "-")
	if normalized == "" {
		return "en-US"
	}
	lower := strings.ToLower(normalized)
	switch {
	case lower == "zh" || strings.HasPrefix(lower, "zh-") || lower == "zh-cn" || lower == "zh-hans":
		return "zh-CN"
	case lower == "ja" || strings.HasPrefix(lower, "ja-"):
		return "ja-JP"
	case lower == "en" || strings.HasPrefix(lower, "en-"):
		return "en-US"
	}
	for _, supported := range SupportedLocales {
		if strings.EqualFold(normalized, supported) {
			return supported
		}
	}
	return "en-US"
}

// FormatValue renders a structured parameter value for interpolation.
func FormatValue(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case bool:
		return strconv.FormatBool(v)
	case int:
		return strconv.Itoa(v)
	case int8:
		return strconv.FormatInt(int64(v), 10)
	case int16:
		return strconv.FormatInt(int64(v), 10)
	case int32:
		return strconv.FormatInt(int64(v), 10)
	case int64:
		return strconv.FormatInt(v, 10)
	case uint:
		return strconv.FormatUint(uint64(v), 10)
	case uint64:
		return strconv.FormatUint(v, 10)
	case float64:
		if v == float64(int64(v)) {
			return strconv.FormatInt(int64(v), 10)
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	case float32:
		return FormatValue(float64(v))
	case json.Number:
		return v.String()
	default:
		return fmt.Sprint(v)
	}
}

// ParamsJSON renders parameters as stable, sorted-key JSON for diagnostics.
func ParamsJSON(params Params) string {
	if len(params) == 0 {
		return "{}"
	}
	ordered := make(map[string]any, len(params))
	for key, value := range params {
		ordered[key] = value
	}
	raw, err := json.Marshal(ordered)
	if err != nil {
		keys := make([]string, 0, len(params))
		for key := range params {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, key := range keys {
			parts = append(parts, fmt.Sprintf("%q=%s", key, FormatValue(params[key])))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	}
	return string(raw)
}

// Interpolate replaces {name} placeholders in template with params. Missing
// parameters leave the placeholder intact and are reported in missing.
func Interpolate(template string, params Params) (message string, missing []string) {
	var builder strings.Builder
	builder.Grow(len(template))
	for {
		start := strings.IndexByte(template, '{')
		if start < 0 {
			builder.WriteString(template)
			break
		}
		end := strings.IndexByte(template[start:], '}')
		if end < 0 {
			builder.WriteString(template)
			break
		}
		end += start
		name := strings.TrimSpace(template[start+1 : end])
		builder.WriteString(template[:start])
		if value, ok := params[name]; ok {
			builder.WriteString(FormatValue(value))
		} else {
			builder.WriteString(template[start : end+1])
			missing = append(missing, name)
		}
		template = template[end+1:]
	}
	return builder.String(), missing
}

// Render resolves code in the catalog and interpolates params. If the code is
// unknown the caller should use the diagnostic fallback (see formerr.Presenter).
func (c *Catalog) Render(code Code, params Params) (string, bool, []string) {
	template, ok := c.Lookup(code)
	if !ok {
		return "", false, nil
	}
	message, missing := Interpolate(template, params)
	return message, true, missing
}
