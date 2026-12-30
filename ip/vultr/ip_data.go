package vultr

import (
	"cloudip/common"
	"cloudip/ip/internal/cache"
	"cloudip/util"
	"errors"
	"fmt"
	"os"
)

type IpDataManagerVultr struct {
	DataURI      string
	DataFile     string
	DataFilePath string
	IpRange      IpRangeDataVultr
	UpdatePolicy common.UpdatePolicy
}

type IpRangeDataVultr struct {
	Updated string `json:"updated"`
	Subnets []struct {
		IPPrefix string `json:"ip_prefix"`
	} `json:"subnets"`
}

func (data IpRangeDataVultr) IsEmpty() bool {
	return data.Updated == "" && len(data.Subnets) == 0
}

func (ipDataManagerVultr *IpDataManagerVultr) downloadData() error {
	common.VerboseOutput("Downloading Vultr IP ranges...")
	if ipDataManagerVultr.DataURI == "" {
		return errors.New("cannot get DataURI")
	}

	vultrIpRangeData, err := ipDataManagerVultr.fetchData()
	if err != nil {
		return err
	}
	return ipDataManagerVultr.writeData(vultrIpRangeData)
}

func (ipDataManagerVultr *IpDataManagerVultr) fetchData() (*IpRangeDataVultr, error) {
	vultrIpRangeData := IpRangeDataVultr{}
	_, err := util.DownloadJSONFromUrl(ipDataManagerVultr.DataURI, &vultrIpRangeData)
	if err != nil {
		return nil, err
	}
	if err := vultrIpRangeData.validate(); err != nil {
		return nil, err
	}
	return &vultrIpRangeData, nil
}

func (ipDataManagerVultr *IpDataManagerVultr) writeData(vultrIpRangeData *IpRangeDataVultr) error {
	if err := vultrIpRangeData.validate(); err != nil {
		return err
	}
	if err := util.WriteJSONFile(ipDataManagerVultr.DataFilePath, vultrIpRangeData); err != nil {
		return err
	}

	ipDataManagerVultr.IpRange = *vultrIpRangeData

	return cache.RecordUpdate(metadataManager, common.Vultr, vultrIpRangeData.Updated,
		fmt.Sprintf("Vultr IP ranges updated [%s]", vultrIpRangeData.Updated))
}

func (ipDataManagerVultr *IpDataManagerVultr) SetUpdatePolicy(policy common.UpdatePolicy) {
	ipDataManagerVultr.UpdatePolicy = policy
}

func (m *IpDataManagerVultr) EnsureDataFile() error {
	m.IpRange = IpRangeDataVultr{}
	return cache.Ensure(cache.Config{
		Name:         "Vultr",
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

func (m *IpDataManagerVultr) refresh() (bool, error) {
	data, err := m.fetchData()
	if err != nil {
		return false, err
	}
	if !metadataManager.IsSignatureExpired(data.Updated) {
		return false, nil
	}
	common.VerboseOutput("Vultr IP ranges are outdated. Updating to the latest version...")
	return true, m.writeData(data)
}

func (ipDataManagerVultr *IpDataManagerVultr) LoadIpData() (*IpRangeDataVultr, error) {
	if !ipDataManagerVultr.IpRange.IsEmpty() {
		return &ipDataManagerVultr.IpRange, nil
	}

	vultrIpRangeData, err := ipDataManagerVultr.readDataFile()
	if err != nil {
		return nil, err
	}

	if err := vultrIpRangeData.validate(); err != nil {
		return nil, err
	}
	ipDataManagerVultr.IpRange = *vultrIpRangeData
	return &ipDataManagerVultr.IpRange, nil
}

func (ipDataManagerVultr *IpDataManagerVultr) readDataFile() (*IpRangeDataVultr, error) {
	vultrIpRangeData := IpRangeDataVultr{}
	ipDataFile, err := os.Open(ipDataManagerVultr.DataFilePath)
	if err != nil {
		return nil, util.ErrorWithInfo(err, "error opening data file")
	}
	defer ipDataFile.Close()

	err = util.ReadJSON(ipDataFile, &vultrIpRangeData)
	if err != nil {
		return nil, util.ErrorWithInfo(err, "error reading data file")
	}

	return &vultrIpRangeData, nil
}

var ipDataManagerVultr = &IpDataManagerVultr{
	DataURI:      getDataUrl(),
	DataFile:     DataFile,
	DataFilePath: DataFilePathVultr,
	IpRange:      IpRangeDataVultr{},
}
