package number

import (
	"fmt"
)

// ErrorCode is a stable, machine-readable reason for a parse failure.
type ErrorCode string

const (
	// ErrEmpty means the field contained no value; it is distinct from zero.
	ErrEmpty           ErrorCode = "EMPTY_INPUT"
	ErrInvalidChar     ErrorCode = "INVALID_CHARACTER"
	ErrSignPosition    ErrorCode = "INVALID_SIGN_POSITION"
	ErrDuplicateSign   ErrorCode = "DUPLICATE_SIGN"
	ErrPercentPosition ErrorCode = "INVALID_PERCENT_POSITION"
	ErrMultiplePercent ErrorCode = "MULTIPLE_PERCENT"
	ErrMultipleDecimal ErrorCode = "MULTIPLE_DECIMAL_SEPARATOR"
	ErrMixedGrouping   ErrorCode = "MIXED_GROUP_SEPARATOR"
	ErrBadGrouping     ErrorCode = "INVALID_GROUPING"
	ErrMissingDigits   ErrorCode = "MISSING_DIGITS"
	ErrUnknownLocale   ErrorCode = "UNKNOWN_LOCALE"
)

// ParseError carries a stable code plus a human-readable explanation.
type ParseError struct {
	Code   ErrorCode
	Input  string
	Detail string
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Detail)
}

func parseError(code ErrorCode, input, detail string) *ParseError {
	return &ParseError{Code: code, Input: input, Detail: detail}
}

// TokenKind classifies each recognized piece of the input.
type TokenKind string

const (
	TokenDigit   TokenKind = "digit"
	TokenGroup   TokenKind = "group_separator"
	TokenDecimal TokenKind = "decimal_separator"
	TokenSign    TokenKind = "sign"
	TokenPercent TokenKind = "percent"
)

// Token is one recognized unit and the exact source slice it came from.
type Token struct {
	Kind  TokenKind `json:"kind"`
	Value string    `json:"value"`
	Start int       `json:"start"`
	End   int       `json:"end"`
}

// Step records one inference so the UI can explain how the value was derived.
type Step struct {
	Order  int    `json:"order"`
	Action string `json:"action"`
	Detail string `json:"detail"`
}

// Result is the structured outcome of parsing one field for one locale.
type Result struct {
	OK             bool        `json:"ok"`
	LocaleID       string      `json:"locale_id"`
	RawInput       string      `json:"raw_input"`
	Empty          bool        `json:"empty"`
	Value          Decimal     `json:"value"`
	IsPercent      bool        `json:"is_percent"`
	Negative       bool        `json:"negative"`
	IntegerDigits  string      `json:"integer_digits"`
	FractionDigits string      `json:"fraction_digits"`
	Tokens         []Token     `json:"tokens"`
	Steps          []Step      `json:"steps"`
	Formatted      string      `json:"formatted"`
	Error          *ParseError `json:"error,omitempty"`
}
