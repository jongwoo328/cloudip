package gcp

import (
	"cloudip/ip/internal/cachetest"
	"cloudip/ip/provider"
	"path/filepath"
	"testing"
)

func TestGCPOfflineWithoutMetadata(t *testing.T) {
	files := map[string]string{DataFile: `{"syncToken":"old","prefixes":[{"ipv4Prefix":"192.0.2.0/24"},{"ipv6Prefix":"2001:db8::/32"}]}`}
	cachetest.Offline(t, &metadataManager, files, func(t *testing.T, dir, url string) *provider.BaseProvider {
		manager := &IpDataManagerGcp{DataURI: url, DataFilePath: filepath.Join(dir, DataFile)}
		original := ipDataManagerGcp
		ipDataManagerGcp = manager
		t.Cleanup(func() { ipDataManagerGcp = original })
		return NewGCPProvider().BaseProvider
	})
}
