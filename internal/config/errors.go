package config

import "fmt"

// Error is a config loading failure — an operational error, always fatal.
// Path locates the offending file when the error is file-scoped; Err keeps
// the wrapped cause (unreadable file, invalid YAML…) for errors.Is/As.
type Error struct {
	Path string
	Msg  string
	Err  error
}

// at wraps a file-scoped failure — the port of Rust's Error::at.
func at(path string, err error) *Error {
	return &Error{Path: path, Err: err}
}

// atf builds a file-scoped message — the port of Rust's Error::at.
func atf(path, format string, args ...any) *Error {
	return &Error{Path: path, Msg: fmt.Sprintf(format, args...)}
}

// Errorf builds an unscoped message — for failures not tied to one file.
func errorf(format string, args ...any) *Error {
	return &Error{Msg: fmt.Sprintf(format, args...)}
}

func (e *Error) Error() string {
	if e.Err != nil {
		return e.Path + ": " + e.Err.Error()
	}

	if e.Path != "" {
		return e.Path + ": " + e.Msg
	}

	return e.Msg
}

func (e *Error) Unwrap() error {
	return e.Err
}
