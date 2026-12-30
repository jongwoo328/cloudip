package cloudflare

import (
	"cloudip/common"
	"cloudip/ip/internal/cache"
	"cloudip/util"
	"errors"
	"io"
	"os"
	"strings"
)

type IpDataManagerCloudflare struct {
	DataURI        string
	DataFileV4     string
	DataFileV6     string
	DataFilePathV4 string
	DataFilePathV6 string
	IpRange        IpRangeDataCloudflare
	UpdatePolicy   common.UpdatePolicy
}

type IpRangeDataCloudflare struct {
	V4CIDRs []string `json:"ipv4_cidrs"`
	V6CIDRs []string `json:"ipv6_cidrs"`
}

type ipListResponseCloudflare struct {
	Success bool `json:"success"`
	Result  struct {
		Etag    string   `json:"etag"`
		V4CIDRs []string `json:"ipv4_cidrs"`
		V6CIDRs []string `json:"ipv6_cidrs"`
	} `json:"result"`
}

func (ipRange IpRangeDataCloudflare) IsEmpty() bool {
	return len(ipRange.V4CIDRs) == 0 && len(ipRange.V6CIDRs) == 0
}

func (m *IpDataManagerCloudflare) downloadData() error {
	common.VerboseOutput("Downloading Cloudflare IP ranges...")
	if m.DataURI == "" {
		return errors.New("cannot get DataURI")
	}

	data, err := m.fetchData()
	if err != nil {
		return err
	}
	return m.writeData(data)
}

func (m *IpDataManagerCloudflare) fetchData() (*ipListResponseCloudflare, error) {
	data := ipListResponseCloudflare{}
	_, err := util.DownloadJSONFromUrl(m.DataURI, &data)
	if err != nil {
		return nil, err
	}
	if err := data.validate(); err != nil {
		return nil, err
	}
	return &data, nil
}

func (m *IpDataManagerCloudflare) writeData(data *ipListResponseCloudflare) error {
	signature, err := data.signature()
	if err != nil {
		return err
	}

	if err := data.validate(); err != nil {
		return err
	}
	ranges := IpRangeDataCloudflare{V4CIDRs: data.Result.V4CIDRs, V6CIDRs: data.Result.V6CIDRs}
	if err := util.WriteJSONFile(m.snapshotPath(), &ranges); err != nil {
		return err
	}

	m.IpRange = ranges

	return cache.RecordUpdate(metadataManager, common.Cloudflare, signature, "Cloudflare IP ranges updated")
}

func (m *IpDataManagerCloudflare) SetUpdatePolicy(policy common.UpdatePolicy) {
	m.UpdatePolicy = policy
}

func (m *IpDataManagerCloudflare) EnsureDataFile() error {
	m.IpRange = IpRangeDataCloudflare{}
	return cache.Ensure(cache.Config{
		Name:     "Cloudflare",
		Exists:   m.cacheExists,
		Policy:   m.UpdatePolicy,
		Metadata: metadataManager,
		Load: func() error {
			_, err := m.LoadIpData()
			return err
		},
		Download: m.downloadData,
		Refresh:  m.refresh,
	})
}

func (m *IpDataManagerCloudflare) cacheExists() (bool, error) {
	if exists, err := m.hasSnapshot(); err != nil || exists {
		return exists, err
	}
	v4, err := util.IsFileExists(m.DataFilePathV4)
	if err != nil {
		return false, err
	}
	v6, err := util.IsFileExists(m.DataFilePathV6)
	return v4 && v6, err
}

func (m *IpDataManagerCloudflare) refresh() (bool, error) {
	data, err := m.fetchData()
	if err != nil {
		return false, err
	}
	signature, err := data.signature()
	if err != nil {
		return false, err
	}
	if !metadataManager.IsSignatureExpired(signature) {
		return false, nil
	}
	common.VerboseOutput("Cloudflare IP ranges are outdated. Updating to the latest version...")
	return true, m.writeData(data)
}

func (m *IpDataManagerCloudflare) LoadIpData() (*IpRangeDataCloudflare, error) {
	if !m.IpRange.IsEmpty() {
		return &m.IpRange, nil
	}

	data, err := m.readDataFile()
	if err != nil {
		return nil, err
	}
	m.IpRange = *data
	return &m.IpRange, nil
}

func readCIDRLines(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, util.ErrorWithInfo(err, "error opening data file")
	}
	defer file.Close()

	content, err := io.ReadAll(file)
	if err != nil {
		return nil, util.ErrorWithInfo(err, "error reading data file")
	}

	lines := strings.Split(string(content), "\n")
	cidrs := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		cidrs = append(cidrs, trimmed)
	}
	return cidrs, nil
}

func (data *ipListResponseCloudflare) signature() (string, error) {
	if data.Result.Etag == "" {
		return "", errors.New("cannot get etag")
	}
	return data.Result.Etag, nil
}

var ipDataManagerCloudflare = &IpDataManagerCloudflare{
	DataURI:        getDataUrl(),
	DataFileV4:     DataFileV4,
	DataFileV6:     DataFileV6,
	DataFilePathV4: DataFilePathCloudflareV4,
	DataFilePathV6: DataFilePathCloudflareV6,
	IpRange:        IpRangeDataCloudflare{},
}
