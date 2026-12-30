package cache

import (
	"cloudip/common"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEnsure(t *testing.T) {
	invalid := errors.New("invalid cache")
	unavailable := errors.New("upstream unavailable")
	denied := &os.PathError{Op: "open", Path: "ranges", Err: os.ErrPermission}
	for _, tc := range []struct {
		name                             string
		missing, offline, fresh, changed bool
		loadErr, remoteErr, fallbackErr  error
		wantCalls                        string
		wantErr, updated, checked        bool
	}{
		{name: "missing", missing: true, wantCalls: "download", updated: true},
		{name: "first download failed", missing: true, remoteErr: unavailable, wantCalls: "download", wantErr: true},
		{name: "offline missing", missing: true, offline: true, wantErr: true},
		{name: "offline existing", offline: true},
		{name: "fresh", fresh: true, wantCalls: "load"},
		{name: "unreadable", loadErr: denied, wantCalls: "load", wantErr: true},
		{name: "fresh but corrupt", fresh: true, loadErr: invalid, wantCalls: "load download", updated: true},
		{name: "failed repair", loadErr: invalid, remoteErr: unavailable, wantCalls: "load download", wantErr: true},
		{name: "unchanged", wantCalls: "load refresh", checked: true},
		{name: "changed", changed: true, wantCalls: "load refresh", updated: true},
		{name: "failed refresh", remoteErr: unavailable, wantCalls: "load refresh load"},
		{name: "failed refresh and fallback", remoteErr: unavailable, fallbackErr: invalid, wantCalls: "load refresh load", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "ranges")
			if !tc.missing {
				if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			before := common.CloudMetadata{Type: common.AWS, Signature: "old", LastChecked: 1}
			if tc.fresh {
				before.LastChecked = time.Now().Unix()
			}
			md := &common.MetadataManager{ProviderDir: dir, MetadataFilePath: filepath.Join(dir, "metadata.json"), Metadata: &common.CloudMetadata{}}
			if !tc.offline {
				if err := md.Write(&before); err != nil {
					t.Fatal(err)
				}
			}
			var calls []string
			publish := func() error {
				if err := os.WriteFile(path, []byte("new"), 0600); err != nil {
					return err
				}
				return RecordUpdate(md, common.AWS, "new", "updated")
			}
			err := Ensure(Config{
				Name: "AWS", DataFilePath: path, Metadata: md, Policy: common.UpdatePolicy{NoUpdate: tc.offline},
				Load: func() error {
					calls = append(calls, "load")
					if len(calls) > 1 {
						return tc.fallbackErr
					}
					return tc.loadErr
				},
				Download: func() error {
					calls = append(calls, "download")
					if tc.remoteErr != nil {
						return tc.remoteErr
					}
					return publish()
				},
				Refresh: func() (bool, error) {
					calls = append(calls, "refresh")
					if tc.changed {
						return true, publish()
					}
					return false, tc.remoteErr
				},
			})
			if got := strings.Join(calls, " "); got != tc.wantCalls {
				t.Errorf("calls = %q, want %q", got, tc.wantCalls)
			}
			if (err != nil) != tc.wantErr {
				t.Fatalf("Ensure error = %v, want error %v", err, tc.wantErr)
			}
			if tc.wantErr {
				for _, cause := range []error{tc.loadErr, tc.remoteErr, tc.fallbackErr} {
					if cause != nil && !errors.Is(err, cause) {
						t.Errorf("error %v lost cause %v", err, cause)
					}
				}
			}
			if tc.offline {
				if _, err := os.Stat(md.MetadataFilePath); !os.IsNotExist(err) {
					t.Fatalf("offline metadata stat = %v", err)
				}
				return
			}
			if err := md.Read(); err != nil {
				t.Fatal(err)
			}
			if !tc.updated && !tc.checked {
				if *md.Metadata != before {
					t.Errorf("metadata changed: %+v", md.Metadata)
				}
				return
			}
			want := before.Signature
			if tc.updated {
				want = "new"
			}
			if md.Metadata.Signature != want || md.Metadata.LastChecked < before.LastChecked || md.Metadata.LastChecked == 1 {
				t.Errorf("unexpected metadata: %+v", md.Metadata)
			}
		})
	}
}

func TestEnsureMetadataWriteFailureUsesCache(t *testing.T) {
	dir := t.TempDir()
	md := &common.MetadataManager{ProviderDir: dir, MetadataFilePath: filepath.Join(dir, "metadata.json"), Metadata: &common.CloudMetadata{Type: common.AWS}}
	loads := 0
	err := Ensure(Config{
		Name: "AWS", Metadata: md,
		Exists: func() (bool, error) { return true, nil },
		Load:   func() error { loads++; return nil },
		Refresh: func() (bool, error) {
			// Force MarkChecked to fail after the remote check.
			md.MetadataFilePath = dir
			return false, nil
		},
	})
	if err != nil || loads != 2 || md.Metadata.LastChecked != 0 {
		t.Fatalf("error=%v loads=%d metadata=%+v", err, loads, md.Metadata)
	}
}
