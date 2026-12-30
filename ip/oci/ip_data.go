package oci

import (
	"cloudip/common"
	"cloudip/ip/internal/cache"
	"cloudip/util"
	"errors"
	"fmt"
	"os"
)

type IpDataManagerOCI struct {
	DataURI      string
	DataFile     string
	DataFilePath string
	IpRange      IpRangeDataOCI
	UpdatePolicy common.UpdatePolicy
}

type CIDR struct {
	CIDR string   `json:"cidr"`
	Tags []string `json:"tags,omitempty"`
}

type IpRangeDataOCI struct {
	LastUpdatedTimestamp string `json:"last_updated_timestamp"`
	Regions              []struct {
		Region    string `json:"region"`
		CIDRs     []CIDR `json:"cidrs"`
		IPv6CIDRs []CIDR `json:"ipv6_cidrs,omitempty"`
	} `json:"regions"`
}

func (data IpRangeDataOCI) IsEmpty() bool {
	return data.LastUpdatedTimestamp == "" && len(data.Regions) == 0
}

func (ipDataManagerOCI *IpDataManagerOCI) downloadData() error {
	common.VerboseOutput("Downloading OCI IP ranges...")
	if ipDataManagerOCI.DataURI == "" {
		return errors.New("cannot get DataURI")
	}

	ociIpRangeData, err := ipDataManagerOCI.fetchData()
	if err != nil {
		return err
	}
	return ipDataManagerOCI.writeData(ociIpRangeData)
}

func (ipDataManagerOCI *IpDataManagerOCI) fetchData() (*IpRangeDataOCI, error) {
	ociIpRangeData := IpRangeDataOCI{}
	_, err := util.DownloadJSONFromUrl(ipDataManagerOCI.DataURI, &ociIpRangeData)
	if err != nil {
		return nil, err
	}
	if err := ociIpRangeData.validate(); err != nil {
		return nil, err
	}
	return &ociIpRangeData, nil
}

func (ipDataManagerOCI *IpDataManagerOCI) writeData(ociIpRangeData *IpRangeDataOCI) error {
	if err := ociIpRangeData.validate(); err != nil {
		return err
	}
	if err := util.WriteJSONFile(ipDataManagerOCI.DataFilePath, ociIpRangeData); err != nil {
		return err
	}

	ipDataManagerOCI.IpRange = *ociIpRangeData

	return cache.RecordUpdate(metadataManager, common.OCI, ociIpRangeData.LastUpdatedTimestamp,
		fmt.Sprintf("OCI IP ranges updated [%s]", ociIpRangeData.LastUpdatedTimestamp))
}

func (ipDataManagerOCI *IpDataManagerOCI) SetUpdatePolicy(policy common.UpdatePolicy) {
	ipDataManagerOCI.UpdatePolicy = policy
}

func (m *IpDataManagerOCI) EnsureDataFile() error {
	m.IpRange = IpRangeDataOCI{}
	return cache.Ensure(cache.Config{
		Name:         "OCI",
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

func (m *IpDataManagerOCI) refresh() (bool, error) {
	data, err := m.fetchData()
	if err != nil {
		return false, err
	}
	if !metadataManager.IsSignatureExpired(data.LastUpdatedTimestamp) {
		return false, nil
	}
	common.VerboseOutput("OCI IP ranges are outdated. Updating to the latest version...")
	return true, m.writeData(data)
}

func (ipDataManagerOCI *IpDataManagerOCI) LoadIpData() (*IpRangeDataOCI, error) {
	if !ipDataManagerOCI.IpRange.IsEmpty() {
		return &ipDataManagerOCI.IpRange, nil
	}

	ociIpRangeData, err := ipDataManagerOCI.readDataFile()
	if err != nil {
		return nil, err
	}

	if err := ociIpRangeData.validate(); err != nil {
		return nil, err
	}
	ipDataManagerOCI.IpRange = *ociIpRangeData
	return &ipDataManagerOCI.IpRange, nil
}

func (ipDataManagerOCI *IpDataManagerOCI) readDataFile() (*IpRangeDataOCI, error) {
	ociIpRangeData := IpRangeDataOCI{}
	ipDataFile, err := os.Open(ipDataManagerOCI.DataFilePath)
	if err != nil {
		return nil, util.ErrorWithInfo(err, "error opening data file")
	}
	defer ipDataFile.Close()

	err = util.ReadJSON(ipDataFile, &ociIpRangeData)
	if err != nil {
		return nil, util.ErrorWithInfo(err, "error reading data file")
	}

	return &ociIpRangeData, nil
}

var ipDataManagerOCI = &IpDataManagerOCI{
	DataURI:      getDataUrl(),
	DataFile:     DataFile,
	DataFilePath: DataFilePathOCI,
	IpRange:      IpRangeDataOCI{},
}
