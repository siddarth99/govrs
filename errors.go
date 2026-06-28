package govrs

import "fmt"

// Error wraps a non-zero status code returned by the underlying VRS library.
type Error struct {
	Code int
}

func (e *Error) Error() string {
	if msg := errorMessage(e.Code); msg != "" {
		return fmt.Sprintf("%s (vrs error %d)", msg, e.Code)
	}
	return fmt.Sprintf("vrs error %d", e.Code)
}

// errorFromCode converts a vrs status code into an error, or nil for success.
func errorFromCode(code int) error {
	if code == 0 {
		return nil
	}
	return &Error{Code: code}
}
