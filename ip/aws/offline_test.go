package aws

import (
	"cloudip/ip/internal/cachetest"
	"cloudip/ip/provider"
	"path/filepath"
	"testing"
)

func TestAWSOfflineWithoutMetadata(t *testing.T) {
	files := map[string]string{DataFile: `{"syncToken":"old","prefixes":[{"ip_prefix":"192.0.2.0/24"}],"ipv6_prefixes":[{"ipv6_prefix":"2001:db8::/32"}]}`}
	cachetest.Offline(t, &metadataManager, files, func(t *testing.T, dir, url string) *provider.BaseProvider {
		manager := &IpDataManagerAws{DataURI: url, DataFilePath: filepath.Join(dir, DataFile)}
		original := ipDataManagerAws
		ipDataManagerAws = manager
		t.Cleanup(func() { ipDataManagerAws = original })
		return NewAWSProvider().BaseProvider
	})
}
