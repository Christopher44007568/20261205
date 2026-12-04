// Package formats implements parsers and serializers for the supported
// translation resource formats (JSON, PO, CSV).
package formats

import (
	"fmt"

	"i18nconv/internal/model"
)

// Format names.
const (
	JSON = "json"
	PO   = "po"
	CSV  = "csv"
)

// Names lists all supported formats.
var Names = []string{JSON, PO, CSV}

// Valid reports whether name is a supported format.
func Valid(name string) bool {
	for _, n := range Names {
		if n == name {
			return true
		}
	}
	return false
}

// Parse decodes content in the given format into a Resource.
func Parse(format string, content []byte) (*model.Resource, error) {
	switch format {
	case JSON:
		return parseJSON(content)
	case PO:
		return parsePO(content)
	case CSV:
		return parseCSV(content)
	}
	return nil, fmt.Errorf("unsupported format %q", format)
}

// Serialize encodes a Resource into the given format.
func Serialize(format string, r *model.Resource) ([]byte, error) {
	switch format {
	case JSON:
		return serializeJSON(r)
	case PO:
		return serializePO(r)
	case CSV:
		return serializeCSV(r)
	}
	return nil, fmt.Errorf("unsupported format %q", format)
}
