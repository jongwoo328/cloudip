package cachetest

import (
	"cloudip/common"
	"cloudip/ip/provider"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// Offline checks the complete provider initialization path without contacting upstream.
func Offline(t *testing.T, metadata **common.MetadataManager, files map[string]string, newProvider func(t *testing.T, dir, url string) *provider.BaseProvider) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected offline request: %s %s", r.Method, r.URL)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	for _, tc := range []struct {
		name, meta string
		invalid    bool
	}{
		{"missing metadata", "", false},
		{"malformed metadata", "{", false},
		{"invalid ranges", "{", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, ".metadata.json")
			original := *metadata
			*metadata = &common.MetadataManager{ProviderDir: dir, MetadataFilePath: path, Metadata: &common.CloudMetadata{Type: original.Metadata.Type}}
			t.Cleanup(func() { *metadata = original })
			if tc.meta != "" {
				if err := os.WriteFile(path, []byte(tc.meta), 0644); err != nil {
					t.Fatal(err)
				}
			}
			for name, data := range files {
				if tc.invalid {
					data = "invalid"
				}
				if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0644); err != nil {
					t.Fatal(err)
				}
			}
			p := newProvider(t, dir, server.URL)
			p.SetUpdatePolicy(common.UpdatePolicy{NoUpdate: true})
			err := p.Initialize()
			if tc.invalid {
				if err == nil {
					t.Fatal("accepted invalid ranges")
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				if ok, err := p.CheckParsedIP(net.ParseIP("192.0.2.1")); err != nil || !ok {
					t.Fatalf("offline match = %v, err = %v", ok, err)
				}
			}
			got, err := os.ReadFile(path)
			if tc.meta == "" {
				if !os.IsNotExist(err) {
					t.Fatalf("metadata created: %q, %v", got, err)
				}
			} else if err != nil || string(got) != tc.meta {
				t.Fatalf("metadata changed: %q, %v", got, err)
			}
		})
	}
}
