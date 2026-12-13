package vultr

import (
	"cloudip/ip/internal/cachetest"
	"cloudip/ip/provider"
	"path/filepath"
	"testing"
)

func TestVultrOfflineWithoutMetadata(t *testing.T) {
	files := map[string]string{DataFile: cachedData}
	cachetest.Offline(t, &metadataManager, files, func(t *testing.T, dir, url string) *provider.BaseProvider {
		manager := &IpDataManagerVultr{DataURI: url, DataFilePath: filepath.Join(dir, DataFile)}
		return newVultrProvider(manager).BaseProvider
	})
}
