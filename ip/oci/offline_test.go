package oci

import (
	"cloudip/ip/internal/cachetest"
	"cloudip/ip/provider"
	"path/filepath"
	"testing"
)

func TestOCIOfflineWithoutMetadata(t *testing.T) {
	files := map[string]string{DataFile: cachedData}
	cachetest.Offline(t, &metadataManager, files, func(t *testing.T, dir, url string) *provider.BaseProvider {
		manager := &IpDataManagerOCI{DataURI: url, DataFilePath: filepath.Join(dir, DataFile)}
		return newOCIProvider(manager).BaseProvider
	})
}
