// Package node exposes the operational configuration and lifecycle of a Galben node.
package node

import "galben.org/node/internal/config"

type (
	// Config contains local resource and network settings, not consensus rules.
	// Obtain a complete configuration with DefaultConfig before overriding
	// fields. Its Validate method does not open files or sockets.
	Config = config.Settings

	// ValidationConfig controls local block admission and signature
	// verification. SignatureWorkers is zero for automatic selection.
	ValidationConfig = config.ValidationSettings

	// P2PConfig controls the transport, peer limits and synchronization
	// budgets.
	P2PConfig = config.P2P

	// FieldError identifies the setting that Config.Validate rejected. It never
	// contains the rejected value.
	FieldError = config.FieldError
)

// Codes of FieldError.
const (
	CodeRequired     = config.CodeRequired
	CodeBelowMinimum = config.CodeBelowMinimum
	CodeAboveMaximum = config.CodeAboveMaximum
	CodeOutOfRange   = config.CodeOutOfRange
	CodeInvalid      = config.CodeInvalid
	CodeTestnetOnly  = config.CodeTestnetOnly
)

// ErrDefaultDir indicates that the caller must supply a data directory.
var ErrDefaultDir = config.ErrDefaultDir

// DefaultConfig resolves platform defaults without opening files or sockets.
// On ErrDefaultDir the other settings are valid. Set DataDir before using the
// configuration.
func DefaultConfig() (Config, error) { return config.Defaults() }
