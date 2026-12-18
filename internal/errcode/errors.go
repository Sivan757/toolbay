package errcode

import "errors"

// Canonical domain sentinel errors shared across ToolBay packages and HTTP/MCP transport mappers.
var (
	ErrValidation     = errors.New("validation error")
	ErrUnauthorized   = errors.New("unauthorized")
	ErrForbidden      = errors.New("forbidden")
	ErrNotFound       = errors.New("not found")
	ErrConflict       = errors.New("conflict")
	ErrQuotaExceeded  = errors.New("quota exceeded")
	ErrNotImplemented = errors.New("not implemented")
)
