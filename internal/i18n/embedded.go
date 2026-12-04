package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
)

//go:embed locales/*.json
var localeFS embed.FS

// EmbeddedCatalogs loads the versioned JSON catalogs bundled with the module.
type EmbeddedCatalogs struct {
	catalogs map[string]*Catalog
}

// LoadEmbedded parses every bundled locale catalog.
func LoadEmbedded() (*EmbeddedCatalogs, error) {
	entries, err := localeFS.ReadDir("locales")
	if err != nil {
		return nil, fmt.Errorf("i18n: read embedded locales: %w", err)
	}
	loaded := &EmbeddedCatalogs{catalogs: make(map[string]*Catalog, len(entries))}
	for _, entry := range entries {
		if entry.IsDir() || !hasJSONSuffix(entry.Name()) {
			continue
		}
		raw, err := localeFS.ReadFile("locales/" + entry.Name())
		if err != nil {
			return nil, fmt.Errorf("i18n: read %s: %w", entry.Name(), err)
		}
		catalog, err := ParseCatalogJSON(raw)
		if err != nil {
			return nil, fmt.Errorf("i18n: parse %s: %w", entry.Name(), err)
		}
		loaded.catalogs[catalog.Locale] = catalog
	}
	return loaded, nil
}

func hasJSONSuffix(name string) bool {
	return len(name) > 5 && name[len(name)-5:] == ".json"
}

// ParseCatalogJSON decodes a catalog document and validates its version.
func ParseCatalogJSON(raw []byte) (*Catalog, error) {
	var catalog Catalog
	if err := json.Unmarshal(raw, &catalog); err != nil {
		return nil, err
	}
	if catalog.Locale == "" {
		return nil, fmt.Errorf("i18n: catalog missing locale")
	}
	if _, err := catalog.Schema(); err != nil {
		return nil, err
	}
	if len(catalog.Messages) == 0 {
		return nil, fmt.Errorf("i18n: catalog %s has no messages", catalog.Locale)
	}
	return &catalog, nil
}

// Catalog implements CatalogProvider for the bundled tables. An unknown locale
// is normalized and always resolves to a usable catalog (en-US by default).
func (e *EmbeddedCatalogs) Catalog(locale string) (*Catalog, error) {
	if e == nil {
		return nil, fmt.Errorf("i18n: nil embedded catalogs")
	}
	canonical := NormalizeLocale(locale)
	if catalog, ok := e.catalogs[canonical]; ok {
		return catalog, nil
	}
	if catalog, ok := e.catalogs["en-US"]; ok {
		return catalog, nil
	}
	return nil, fmt.Errorf("i18n: no catalog for locale %q", locale)
}

// MustEmbedded returns the bundled catalogs or panics at startup.
func MustEmbedded() *EmbeddedCatalogs {
	catalogs, err := LoadEmbedded()
	if err != nil {
		panic(err)
	}
	return catalogs
}
