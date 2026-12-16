package common

import (
	"fmt"
	"os"
	"testing"
)

func TestRepairCachePreservesFileErrors(t *testing.T) {
	loadErr := fmt.Errorf("read cache: %w", &os.PathError{Op: "open", Path: "ranges.json", Err: os.ErrPermission})
	err := RepairCache(loadErr, func() error {
		t.Fatal("unexpected download for inaccessible file")
		return nil
	})
	if err != loadErr {
		t.Fatalf("expected original file error, got %v", err)
	}
}
