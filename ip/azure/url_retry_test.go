package azure

import (
	"cloudip/common"
	"cloudip/ip"
	"cloudip/ip/provider"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

type pageTransport func(*http.Request) (*http.Response, error)

func (f pageTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func downloadPage(html string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(html))}
}

func TestAzureRetryDownloadURLNextBatch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Last-Modified", "Mon, 01 Jun 2026 00:00:00 GMT")
		io.WriteString(w, `{"changeNumber":1,"values":[{"properties":{"addressPrefixes":["192.0.2.0/24"]}}]}`)
	}))
	defer server.Close()

	for _, tc := range []struct {
		name string
		html string
		err  error
	}{
		{name: "network error", err: errors.New("connection failed")},
		{name: "missing link", html: "<html></html>"},
		{name: "invalid URL", html: `<section aria-label="download action"><a href="#">Download</a></section>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			oldClient, oldManager, oldMetadata := dataURLClient, ipDataManagerAzure, metadataManager
			t.Cleanup(func() {
				dataURLClient, ipDataManagerAzure, metadataManager = oldClient, oldManager, oldMetadata
			})
			dir := t.TempDir()
			ipDataManagerAzure = &IpDataManagerAzure{DataFilePath: filepath.Join(dir, DataFile)}
			metadataManager = &common.MetadataManager{
				ProviderDir: dir, MetadataFilePath: filepath.Join(dir, MetadataFile),
				Metadata: &common.CloudMetadata{Type: common.Azure},
			}
			requests := 0
			dataURLClient = &http.Client{Transport: pageTransport(func(*http.Request) (*http.Response, error) {
				requests++
				if requests == 1 {
					if tc.err != nil {
						return nil, tc.err
					}
					return downloadPage(tc.html), nil
				}
				return downloadPage(`<section aria-label="download action"><a href="` + server.URL + `">Download</a></section>`), nil
			})}
			checker := ip.NewIPChecker(map[common.CloudProvider]provider.CloudProvider{
				common.Azure: NewAzureProvider(),
			}, []common.CloudProvider{common.Azure})
			ips := []string{"192.0.2.1", "192.0.2.2"}
			for _, result := range checker.Check(ips) {
				if result.Error == nil {
					t.Fatalf("expected URL resolution failure for %s", result.Ip)
				}
			}
			if requests != 1 || ipDataManagerAzure.DataURI != "" {
				t.Fatalf("failed batch: requests=%d, URL=%q", requests, ipDataManagerAzure.DataURI)
			}
			for range 2 {
				for _, result := range checker.Check(ips) {
					if result.Error != nil || result.Provider != common.Azure {
						t.Fatalf("expected Azure match, got %+v", result)
					}
				}
			}
			if requests != 2 || ipDataManagerAzure.DataURI != server.URL {
				t.Fatalf("after retry: requests=%d, URL=%q", requests, ipDataManagerAzure.DataURI)
			}
		})
	}
}
