package digitalocean

import (
	"bytes"
	"cloudip/common"
	"cloudip/ip/internal/cache"
	"cloudip/util"
	"errors"
	"os"
)

type IpDataManagerDigitalOcean struct {
	DataURI      string
	DataFile     string
	DataFilePath string
	IpRange      IpRangeDataDigitalOcean
	UpdatePolicy common.UpdatePolicy
}

type IpRangeDataDigitalOcean struct {
	CIDRs []string `json:"cidrs"`
}

func (data IpRangeDataDigitalOcean) IsEmpty() bool { return len(data.CIDRs) == 0 }

func (ipDataManagerDigitalOcean *IpDataManagerDigitalOcean) downloadData() error {
	common.VerboseOutput("Downloading DigitalOcean IP ranges...")
	if ipDataManagerDigitalOcean.DataURI == "" {
		return errors.New("cannot get DataURI")
	}

	digitaloceanIpRangeData, err := ipDataManagerDigitalOcean.fetchData()
	if err != nil {
		return err
	}
	return ipDataManagerDigitalOcean.writeData(digitaloceanIpRangeData)
}

func (m *IpDataManagerDigitalOcean) fetchData() (*IpRangeDataDigitalOcean, error) {
	body, err := util.DownloadFromUrl(m.DataURI)
	if err != nil {
		return nil, err
	}
	return decodeGeofeed(bytes.NewReader(body))
}

func (ipDataManagerDigitalOcean *IpDataManagerDigitalOcean) writeData(digitaloceanIpRangeData *IpRangeDataDigitalOcean) error {
	if err := digitaloceanIpRangeData.validate(); err != nil {
		return err
	}
	if err := util.WriteJSONFile(ipDataManagerDigitalOcean.DataFilePath, digitaloceanIpRangeData); err != nil {
		return err
	}

	ipDataManagerDigitalOcean.IpRange = *digitaloceanIpRangeData

	return cache.RecordUpdate(metadataManager, common.DigitalOcean, digitaloceanIpRangeData.signature(), "DigitalOcean IP ranges updated")
}

func (ipDataManagerDigitalOcean *IpDataManagerDigitalOcean) SetUpdatePolicy(policy common.UpdatePolicy) {
	ipDataManagerDigitalOcean.UpdatePolicy = policy
}

func (m *IpDataManagerDigitalOcean) EnsureDataFile() error {
	m.IpRange = IpRangeDataDigitalOcean{}
	return cache.Ensure(cache.Config{
		Name:         "DigitalOcean",
		DataFilePath: m.DataFilePath,
		Policy:       m.UpdatePolicy,
		Metadata:     metadataManager,
		Load: func() error {
			_, err := m.LoadIpData()
			return err
		},
		Download: m.downloadData,
		Refresh:  m.refresh,
	})
}

func (m *IpDataManagerDigitalOcean) refresh() (bool, error) {
	data, err := m.fetchData()
	if err != nil {
		return false, err
	}
	if !metadataManager.IsSignatureExpired(data.signature()) {
		return false, nil
	}
	common.VerboseOutput("DigitalOcean IP ranges are outdated. Updating to the latest version...")
	return true, m.writeData(data)
}

func (ipDataManagerDigitalOcean *IpDataManagerDigitalOcean) LoadIpData() (*IpRangeDataDigitalOcean, error) {
	if !ipDataManagerDigitalOcean.IpRange.IsEmpty() {
		return &ipDataManagerDigitalOcean.IpRange, nil
	}

	digitaloceanIpRangeData, err := ipDataManagerDigitalOcean.readDataFile()
	if err != nil {
		return nil, err
	}

	if err := digitaloceanIpRangeData.validate(); err != nil {
		return nil, err
	}
	ipDataManagerDigitalOcean.IpRange = *digitaloceanIpRangeData
	return &ipDataManagerDigitalOcean.IpRange, nil
}

func (ipDataManagerDigitalOcean *IpDataManagerDigitalOcean) readDataFile() (*IpRangeDataDigitalOcean, error) {
	digitaloceanIpRangeData := IpRangeDataDigitalOcean{}
	ipDataFile, err := os.Open(ipDataManagerDigitalOcean.DataFilePath)
	if err != nil {
		return nil, util.ErrorWithInfo(err, "error opening data file")
	}
	defer ipDataFile.Close()

	err = util.ReadJSON(ipDataFile, &digitaloceanIpRangeData)
	if err != nil {
		return nil, util.ErrorWithInfo(err, "error reading data file")
	}

	return &digitaloceanIpRangeData, nil
}

var ipDataManagerDigitalOcean = &IpDataManagerDigitalOcean{
	DataURI:      getDataUrl(),
	DataFile:     DataFile,
	DataFilePath: DataFilePathDigitalOcean,
	IpRange:      IpRangeDataDigitalOcean{},
}
