package gcp

import (
	"cloudip/common"
	"cloudip/ip/internal/cache"
	"cloudip/util"
	"errors"
	"fmt"
	"os"
)

type IpDataManagerGcp struct {
	DataURI      string
	DataFile     string
	DataFilePath string
	IpRange      IpRangeDataGcp
	UpdatePolicy common.UpdatePolicy
}

type IpRangeDataGcp struct {
	SyncToken    string `json:"syncToken"`
	CreationTime string `json:"creationTime"`
	Prefixes     []struct {
		Ipv4Prefix string `json:"ipv4Prefix"`
		Ipv6Prefix string `json:"ipv6Prefix"`
		Service    string `json:"service"`
		Scope      string `json:"scope"`
	} `json:"prefixes"`
}

func (ipRange IpRangeDataGcp) IsEmpty() bool {
	return ipRange.SyncToken == "" &&
		ipRange.CreationTime == "" &&
		len(ipRange.Prefixes) == 0
}

func (ipDataManagerGcp *IpDataManagerGcp) downloadData() error {
	common.VerboseOutput("Downloading GCP IP ranges...")
	if ipDataManagerGcp.DataURI == "" {
		return errors.New("cannot get DataURI")
	}

	gcpIpRangeData, err := ipDataManagerGcp.fetchData()
	if err != nil {
		return err
	}
	return ipDataManagerGcp.writeData(gcpIpRangeData)
}

func (ipDataManagerGcp *IpDataManagerGcp) fetchData() (*IpRangeDataGcp, error) {
	gcpIpRangeData := IpRangeDataGcp{}
	_, err := util.DownloadJSONFromUrl(ipDataManagerGcp.DataURI, &gcpIpRangeData)
	if err != nil {
		return nil, err
	}
	if err := gcpIpRangeData.validate(); err != nil {
		return nil, err
	}
	return &gcpIpRangeData, nil
}

func (ipDataManagerGcp *IpDataManagerGcp) writeData(gcpIpRangeData *IpRangeDataGcp) error {
	if err := gcpIpRangeData.validate(); err != nil {
		return err
	}
	if err := util.WriteJSONFile(ipDataManagerGcp.DataFilePath, gcpIpRangeData); err != nil {
		return err
	}

	ipDataManagerGcp.IpRange = *gcpIpRangeData

	return cache.RecordUpdate(metadataManager, common.GCP, gcpIpRangeData.SyncToken,
		fmt.Sprintf("GCP IP ranges updated [%s]", gcpIpRangeData.CreationTime))
}

func (ipDataManagerGcp *IpDataManagerGcp) SetUpdatePolicy(policy common.UpdatePolicy) {
	ipDataManagerGcp.UpdatePolicy = policy
}

func (m *IpDataManagerGcp) EnsureDataFile() error {
	m.IpRange = IpRangeDataGcp{}
	return cache.Ensure(cache.Config{
		Name:         "GCP",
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

func (m *IpDataManagerGcp) refresh() (bool, error) {
	data, err := m.fetchData()
	if err != nil {
		return false, err
	}
	if !metadataManager.IsSignatureExpired(data.SyncToken) {
		return false, nil
	}
	common.VerboseOutput("GCP IP ranges are outdated. Updating to the latest version...")
	return true, m.writeData(data)
}

func (ipDataManagerGcp *IpDataManagerGcp) LoadIpData() (*IpRangeDataGcp, error) {
	if !ipDataManagerGcp.IpRange.IsEmpty() {
		return &ipDataManagerGcp.IpRange, nil
	}

	gcpIpRangeData, err := ipDataManagerGcp.readDataFile()
	if err != nil {
		return nil, err
	}

	if err := gcpIpRangeData.validate(); err != nil {
		return nil, err
	}
	ipDataManagerGcp.IpRange = *gcpIpRangeData
	return &ipDataManagerGcp.IpRange, nil
}

func (ipDataManagerGcp *IpDataManagerGcp) readDataFile() (*IpRangeDataGcp, error) {
	gcpIpRangeData := IpRangeDataGcp{}
	ipDataFile, err := os.Open(ipDataManagerGcp.DataFilePath)
	if err != nil {
		return nil, util.ErrorWithInfo(err, "error opening data file")
	}
	defer ipDataFile.Close()

	err = util.ReadJSON(ipDataFile, &gcpIpRangeData)
	if err != nil {
		return nil, util.ErrorWithInfo(err, "error reading data file")
	}

	return &gcpIpRangeData, nil
}

var ipDataManagerGcp = &IpDataManagerGcp{
	DataURI:      getDataUrl(),
	DataFile:     DataFile,
	DataFilePath: DataFilePathGcp,
	IpRange:      IpRangeDataGcp{},
}
