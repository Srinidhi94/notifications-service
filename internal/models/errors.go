package models

import "errors"

// Validation errors for Event model.
var (
	ErrMissingEventID       = errors.New("event_id is required")
	ErrMissingEventType     = errors.New("event_type is required")
	ErrMissingOrgID         = errors.New("org_id is required")
	ErrInvalidSeverity      = errors.New("severity must be CRITICAL, HIGH, MEDIUM, or LOW")
	ErrMissingTemplateID    = errors.New("template_id is required")
	ErrMissingNotifyTargets = errors.New("at least one role or user must be specified in notify targets")
)
