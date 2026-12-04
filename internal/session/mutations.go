package session

import (
	"fmt"

	"multilang-compare/internal/compare"
)

// originTarget identifies the exact resource key + locale whose provenance
// must be rewritten. An empty locale matches every locale of the key.
type originTarget struct {
	key    string
	locale string
}

// rerun executes the comparison and rewrites diff provenance for the given
// targets: patched or restored coordinates carry their own origin, all other
// coordinates keep the plain "compare" origin. This lets clients trace every
// diff back to its source after a targeted fix or a checkpoint restore.
func (s *Session) rerun(entryID, source string, targets map[originTarget]string) (compare.Response, error) {
	resp, err := s.runLocked(entryID, source)
	if err != nil {
		return compare.Response{}, err
	}
	for rowIdx := range resp.Rows {
		for entryIdx := range resp.Rows[rowIdx].Entries {
			entry := &resp.Rows[rowIdx].Entries[entryIdx]
			origin, ok := targets[originTarget{key: resp.Rows[rowIdx].Key, locale: entry.Locale}]
			if !ok {
				origin, ok = targets[originTarget{key: resp.Rows[rowIdx].Key}]
			}
			if !ok {
				continue
			}
			for sourceIdx := range entry.DiffSources {
				entry.DiffSources[sourceIdx].Origin = origin
				entry.DiffSources[sourceIdx].Entry = entryID
			}
		}
	}
	return resp, nil
}

// SetBase switches the base locale and immediately recomputes all variable,
// term and length statistics against the new base.
func (s *Session) SetBase(locale, source string) (compare.Response, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	found := false
	for _, bundle := range s.state.Locales {
		if bundle.Locale == locale {
			found = true
		}
	}
	if !found {
		entryID := newID("cmp")
		s.state.FailedBranches = append(s.state.FailedBranches, FailedBranch{
			EntryID: entryID, Source: source, Locale: locale,
			Reason: fmt.Sprintf("locale %q is not part of this session", locale),
			At:     nowUTC(),
		})
		s.state.History = append(s.state.History,
			fmt.Sprintf("%s base-switch FAILED source=%s locale=%s", nowUTC(), source, locale))
		return compare.Response{}, entryID, fmt.Errorf("locale %q is not part of this session", locale)
	}
	s.state.BaseLocale = locale
	s.state.Version++
	s.state.UpdatedAt = nowUTC()
	entryID := newID("cmp")
	resp, err := s.rerun(entryID, source, nil)
	if err != nil {
		return compare.Response{}, entryID, err
	}
	return resp, entryID, nil
}

// PatchKey fixes a single resource key in a single locale. No other key and
// no other locale's result is touched; the provenance of the patched row is
// marked "patch".
func (s *Session) PatchKey(locale, key, value, source string) (compare.Response, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.state.Locales {
		if s.state.Locales[i].Locale != locale {
			continue
		}
		if s.state.Locales[i].Items == nil {
			s.state.Locales[i].Items = map[string]string{}
		}
		s.state.Locales[i].Items[key] = value
		s.state.Version++
		s.state.UpdatedAt = nowUTC()
		entryID := newID("cmp")
		resp, err := s.rerun(entryID, source, map[originTarget]string{
			{key: key, locale: locale}: "patch",
		})
		if err != nil {
			return compare.Response{}, entryID, err
		}
		s.state.History = append(s.state.History,
			fmt.Sprintf("%s patch source=%s key=%s locale=%s version=%d",
				nowUTC(), source, key, locale, s.state.Version))
		return resp, entryID, nil
	}
	return compare.Response{}, "", fmt.Errorf("locale %q not found", locale)
}

// SetHidden marks locales incomplete and hides them from the view. Hiding
// never deletes bundles, rows or diff results: the same data is restored by
// toggling visibility again.
func (s *Session) SetHidden(locales []string, source string) ([]string, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	allowed := map[string]bool{}
	for _, bundle := range s.state.Locales {
		allowed[bundle.Locale] = true
	}
	kept := []string{}
	for _, locale := range locales {
		if allowed[locale] && locale != s.state.BaseLocale {
			kept = append(kept, locale)
		}
	}
	s.state.HiddenLocales = kept
	s.state.Version++
	s.state.UpdatedAt = nowUTC()
	s.state.History = append(s.state.History,
		fmt.Sprintf("%s hide source=%s locales=%v version=%d", nowUTC(), source, kept, s.state.Version))
	return append([]string(nil), kept...), s.state.Version
}

// SetDirection independently saves the preview text direction for one locale.
// The stored direction is decoupled from the bundle's intrinsic RTL flag.
func (s *Session) SetDirection(locale string, rtl bool, source string) (Direction, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	found := false
	for _, bundle := range s.state.Locales {
		if bundle.Locale == locale {
			found = true
		}
	}
	if !found {
		return Direction{}, fmt.Errorf("locale %q not found", locale)
	}
	dir := "ltr"
	if rtl {
		dir = "rtl"
	}
	direction := Direction{Locale: locale, RTL: rtl, Dir: dir, UpdatedAt: nowUTC()}
	s.state.Directions[locale] = direction
	s.state.Version++
	s.state.UpdatedAt = nowUTC()
	s.state.History = append(s.state.History,
		fmt.Sprintf("%s direction source=%s locale=%s dir=%s version=%d",
			nowUTC(), source, locale, dir, s.state.Version))
	return direction, nil
}
