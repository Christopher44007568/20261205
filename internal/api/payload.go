package api

import (
	"multilang-compare/internal/compare"
	"multilang-compare/internal/session"
)

func newStoreForTest() *session.Store {
	return session.NewStore()
}

type localeBundle = compare.Bundle

func termFromPayload(term termPayload) compare.Term {
	return compare.Term{
		ID:            term.ID,
		Source:        term.Source,
		Translations:  term.Translations,
		CaseSensitive: term.CaseSensitive,
	}
}
