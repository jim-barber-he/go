package util

import (
	"errors"
)

var (
	errCommandTimedOut = errors.New("command timed out")
	errMarshalFiltered = errors.New("failed to marshal filtered fields to JSON")
	errMarshalValue    = errors.New("failed to marshal value to JSON")
	errTerminalSize    = errors.New("failed to get terminal size")
	errUnmarshalFields = errors.New("failed to unmarshal JSON into fields")
)
