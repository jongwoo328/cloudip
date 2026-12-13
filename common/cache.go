package common

import (
	"errors"
	"os"
)

// RepairCache replaces malformed ranges, never files that failed to open or read.
func RepairCache(loadErr error, download func() error) error {
	var pathErr *os.PathError
	if errors.As(loadErr, &pathErr) {
		return loadErr
	}
	if err := download(); err != nil {
		return errors.Join(loadErr, err)
	}
	return nil
}
