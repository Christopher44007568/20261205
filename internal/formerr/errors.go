package formerr

import "errors"

// Batch input validation errors.
var (
	ErrBatchMissingID    = errors.New("formerr: batch record missing id")
	ErrBatchMissingField = errors.New("formerr: batch error record missing field")
	ErrBatchMissingCode  = errors.New("formerr: batch error record missing code")
)
