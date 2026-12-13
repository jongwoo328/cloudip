package cloudflare

import (
	"cloudip/ip/internal/cachetest"
	"cloudip/ip/provider"
	"path/filepath"
	"testing"
)

func TestCloudflareOfflineWithoutMetadata(t *testing.T) {
	files := map[string]string{"cloudflare.json": `{"ipv4_cidrs":["192.0.2.0/24"]}`}
	cachetest.Offline(t, &metadataManager, files, func(t *testing.T, dir, url string) *provider.BaseProvider {
		manager := &IpDataManagerCloudflare{DataURI: url, DataFilePathV4: filepath.Join(dir, DataFileV4), DataFilePathV6: filepath.Join(dir, DataFileV6)}
		original := ipDataManagerCloudflare
		ipDataManagerCloudflare = manager
		t.Cleanup(func() { ipDataManagerCloudflare = original })
		return NewCloudflareProvider().BaseProvider
	})
}

func TestCloudflareOfflineLegacyWithoutMetadata(t *testing.T) {
	files := map[string]string{DataFileV4: "192.0.2.0/24", DataFileV6: "2001:db8::/32"}
	cachetest.Offline(t, &metadataManager, files, func(t *testing.T, dir, url string) *provider.BaseProvider {
		manager := &IpDataManagerCloudflare{DataURI: url, DataFilePathV4: filepath.Join(dir, DataFileV4), DataFilePathV6: filepath.Join(dir, DataFileV6)}
		original := ipDataManagerCloudflare
		ipDataManagerCloudflare = manager
		t.Cleanup(func() { ipDataManagerCloudflare = original })
		return NewCloudflareProvider().BaseProvider
	})
}
