// Package elevate holds the system-scope elevation layer (ADR-0002): a
// re-exec'd copy of the binary serves serialized operations through an
// elevation front-end, wrapped by a lazy System for the parent side.
package elevate
