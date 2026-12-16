package azure

import (
	"cloudip/ip/internal/cachetest"
	"cloudip/ip/provider"
	"path/filepath"
	"testing"
)

func TestAzureOfflineWithoutMetadata(t *testing.T) {
	files := map[string]string{DataFile: `{"changeNumber":2,"values":[{"properties":{"addressPrefixes":["192.0.2.0/24","2001:db8::/32"]}}]}`}
	cachetest.Offline(t, &metadataManager, files, func(t *testing.T, dir, url string) *provider.BaseProvider {
		manager := &IpDataManagerAzure{DataURI: url, DataFilePath: filepath.Join(dir, DataFile)}
		original := ipDataManagerAzure
		ipDataManagerAzure = manager
		t.Cleanup(func() { ipDataManagerAzure = original })
		return NewAzureProvider().BaseProvider
	})
}
