// Package cachetest exercises shared cache behavior against real provider managers.
package cachetest

import (
	"bytes"
	"cloudip/common"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

type Manager interface {
	EnsureDataFile() error
	SetUpdatePolicy(common.UpdatePolicy)
}

func Recovery(t *testing.T, metadata **common.MetadataManager, body string, newManager func(dir, url string) (Manager, string)) {
	for _, tc := range []struct {
		name, corrupt        string
		fresh, fail, offline bool
	}{
		{"expired", "{", false, false, false},
		{"fresh invalid ranges", "{}", true, false, false},
		{"failed repair", "{", false, true, false},
		{"offline", "{", false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var gets atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Last-Modified", "Mon, 01 Jun 2026 00:00:00 GMT")
				w.Header().Set("ETag", `"new"`)
				if r.Method == http.MethodHead {
					if tc.offline {
						t.Error("offline HEAD")
					}
					return
				}
				if gets.Add(1) > 1 && tc.fail {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				w.Write([]byte(body))
			}))
			defer server.Close()
			dir := t.TempDir()
			original := *metadata
			md := &common.MetadataManager{ProviderDir: dir, MetadataFilePath: filepath.Join(dir, ".metadata.json"), Metadata: &common.CloudMetadata{Type: original.Metadata.Type}}
			*metadata = md
			t.Cleanup(func() { *metadata = original })
			// Seed the provider's actual signature, then corrupt only the data file.
			manager, path := newManager(dir, server.URL)
			if err := manager.EnsureDataFile(); err != nil {
				t.Fatal(err)
			}
			seed, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !tc.fresh {
				if err := md.MarkChecked(time.Unix(1, 0)); err != nil {
					t.Fatal(err)
				}
			}
			before := *md.Metadata
			if err := os.WriteFile(path, []byte(tc.corrupt), 0644); err != nil {
				t.Fatal(err)
			}
			manager.SetUpdatePolicy(common.UpdatePolicy{NoUpdate: tc.offline})
			err = manager.EnsureDataFile()
			if tc.fail || tc.offline {
				if tc.fail && err == nil {
					t.Fatal("repair failure hidden")
				}
				if err := md.Read(); err != nil {
					t.Fatal(err)
				}
				if *md.Metadata != before {
					t.Fatal("metadata advanced without a valid cache")
				}
				if tc.offline && gets.Load() != 1 {
					t.Fatal("offline GET")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if gets.Load() != 2 || md.Metadata.LastChecked <= 1 {
				t.Fatalf("expected one repair GET and fresh metadata, got %d total GETs and %+v", gets.Load(), md.Metadata)
			}
			repaired, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(seed, repaired) {
				t.Fatalf("cache not restored: %v", err)
			}
			next, _ := newManager(dir, server.URL)
			if err := next.EnsureDataFile(); err != nil {
				t.Fatal(err)
			}
			if gets.Load() != 2 {
				t.Fatal("repaired cache was downloaded again")
			}
		})
	}
}
