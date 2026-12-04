package i18n

import (
	"errors"
	"fmt"
)

// ErrNoCompatibleCatalog is returned when neither the primary loader nor any
// candidate provides a catalog whose schema version satisfies the requirement.
var ErrNoCompatibleCatalog = errors.New("i18n: no version-compatible catalog candidate")

// CatalogLoader loads a catalog for one locale. Production code is backed by
// files or embedded resources; tests supply interface stubs that can return
// an error on the exceptional branch.
type CatalogLoader interface {
	Load(locale string) (*Catalog, error)
}

// CatalogProvider is the read-side lookup used by the presenter.
type CatalogProvider interface {
	Catalog(locale string) (*Catalog, error)
}

// Attempt records one resolution try for diagnostics and tests.
type Attempt struct {
	Source  string
	Version string
	Locale  string
	OK      bool
	Reason  string
}

// Selection is the result of ResolveCatalog.
type Selection struct {
	Catalog  *Catalog
	Selected string // "primary" or "candidate"
	Attempts []Attempt
}

// ResolveCatalog resolves a locale catalog. The primary loader is tried first.
// On the exceptional branch (loader error, missing catalog or incompatible
// schema version) the supplied candidate catalogs are ranked by semantic
// version comparison and the highest version compatible with required is
// selected. This is the extension point exercised by Go interface stubs that
// return candidates for exception branches.
func ResolveCatalog(locale string, primary CatalogLoader, candidates []*Catalog, required Version) (*Selection, error) {
	canonical := NormalizeLocale(locale)
	selection := &Selection{}

	if primary != nil {
		catalog, err := primary.Load(canonical)
		if err == nil && catalog != nil {
			version, versionErr := catalog.Schema()
			if versionErr != nil {
				selection.Attempts = append(selection.Attempts, Attempt{
					Source: "primary", Locale: catalog.Locale, Version: catalog.SchemaVersion,
					OK: false, Reason: "invalid schema version: " + versionErr.Error(),
				})
			} else if !version.Compatible(required) {
				selection.Attempts = append(selection.Attempts, Attempt{
					Source: "primary", Locale: catalog.Locale, Version: version.String(),
					OK: false, Reason: fmt.Sprintf("schema %s incompatible with required %s", version, required),
				})
			} else {
				selection.Catalog = catalog
				selection.Selected = "primary"
				selection.Attempts = append(selection.Attempts, Attempt{
					Source: "primary", Locale: catalog.Locale, Version: version.String(), OK: true,
				})
				return selection, nil
			}
		} else {
			reason := "primary returned no catalog"
			if err != nil {
				reason = "primary error: " + err.Error()
			}
			selection.Attempts = append(selection.Attempts, Attempt{Source: "primary", OK: false, Reason: reason})
		}
	}

	var best *Catalog
	var bestVersion Version
	for index, candidate := range candidates {
		if candidate == nil {
			continue
		}
		version, err := candidate.Schema()
		if err != nil {
			selection.Attempts = append(selection.Attempts, Attempt{
				Source: fmt.Sprintf("candidate[%d]", index), Locale: candidate.Locale,
				Version: candidate.SchemaVersion, OK: false, Reason: "invalid schema version: " + err.Error(),
			})
			continue
		}
		if NormalizeLocale(candidate.Locale) != canonical {
			selection.Attempts = append(selection.Attempts, Attempt{
				Source: fmt.Sprintf("candidate[%d]", index), Locale: candidate.Locale,
				Version: version.String(), OK: false, Reason: "locale mismatch",
			})
			continue
		}
		if !version.Compatible(required) {
			selection.Attempts = append(selection.Attempts, Attempt{
				Source: fmt.Sprintf("candidate[%d]", index), Locale: candidate.Locale,
				Version: version.String(), OK: false,
				Reason: fmt.Sprintf("schema %s incompatible with required %s", version, required),
			})
			continue
		}
		if best == nil || version.Compare(bestVersion) > 0 {
			best = candidate
			bestVersion = version
		}
		selection.Attempts = append(selection.Attempts, Attempt{
			Source: fmt.Sprintf("candidate[%d]", index), Locale: candidate.Locale,
			Version: version.String(), OK: true, Reason: "compatible candidate",
		})
	}

	if best == nil {
		return selection, fmt.Errorf("%w for locale %q (required schema %s)", ErrNoCompatibleCatalog, canonical, required)
	}
	selection.Catalog = best
	selection.Selected = "candidate"
	return selection, nil
}

// LoaderFunc adapts a function to CatalogLoader for tests and wiring.
type LoaderFunc func(locale string) (*Catalog, error)

// Load implements CatalogLoader.
func (f LoaderFunc) Load(locale string) (*Catalog, error) { return f(locale) }

// Resolver is a CatalogProvider backed by ResolveCatalog with candidates.
type Resolver struct {
	Primary    CatalogLoader
	Candidates []*Catalog
	Required   Version
}

// Catalog implements CatalogProvider.
func (r *Resolver) Catalog(locale string) (*Catalog, error) {
	if r == nil {
		return nil, ErrNoCompatibleCatalog
	}
	selection, err := ResolveCatalog(locale, r.Primary, r.Candidates, r.Required)
	if err != nil {
		return nil, err
	}
	return selection.Catalog, nil
}
