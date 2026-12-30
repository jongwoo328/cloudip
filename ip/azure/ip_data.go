package azure

import (
	"cloudip/common"
	"cloudip/ip/internal/cache"
	"cloudip/util"
	"fmt"
	"os"
	"sync"
	"time"
)

type IpDataManagerAzure struct {
	DataURI      string
	DataFile     string
	DataFilePath string
	IpRange      IpRangeDataAzure
	UpdatePolicy common.UpdatePolicy
	dataURIMu    sync.Mutex
}

type IpRangeDataAzure struct {
	ChangeNumber int    `json:"changeNumber"`
	Cloud        string `json:"cloud"`
	Values       []struct {
		Name       string `json:"name"`
		Id         string `json:"id"`
		Properties struct {
			ChangeNumber    int      `json:"changeNumber"`
			Region          string   `json:"region"`
			RegionId        int      `json:"regionId"`
			Platform        string   `json:"platform"`
			SystemService   string   `json:"systemService"`
			AddressPrefixes []string `json:"addressPrefixes"`
			NetworkFeatures []string `json:"networkFeatures"`
		} `json:"properties"`
	} `json:"values"`
}

func (ipDataManagerAzure *IpDataManagerAzure) ensureDataURI() error {
	ipDataManagerAzure.dataURIMu.Lock()
	defer ipDataManagerAzure.dataURIMu.Unlock()

	if ipDataManagerAzure.DataURI != "" {
		return nil
	}

	dataURI, err := getDataUrl()
	if err != nil {
		return err
	}

	ipDataManagerAzure.DataURI = dataURI
	return nil
}

func (ipRange IpRangeDataAzure) IsEmpty() bool {
	return ipRange.ChangeNumber == 0 &&
		len(ipRange.Values) == 0
}

func (ipDataManagerAzure *IpDataManagerAzure) GetLastModifiedUpstream() (time.Time, error) {
	if err := ipDataManagerAzure.ensureDataURI(); err != nil {
		return time.Time{}, err
	}

	headers, err := util.GetHeadRequestHeader(ipDataManagerAzure.DataURI)
	if err != nil {
		err = util.ErrorWithInfo(err, "error getting header from request")
		util.PrintErrorTrace(err)
		return time.Time{}, err
	}

	lastModified := headers.Get("Last-Modified")
	lastModifiedDate, err := time.Parse(time.RFC1123, lastModified)
	if err != nil {
		err := util.ErrorWithInfo(err, "error parsing Date header")
		util.PrintErrorTrace(err)
		return time.Time{}, err
	}

	return lastModifiedDate, nil
}

func (ipDataManagerAzure *IpDataManagerAzure) downloadData() error {
	common.VerboseOutput("Downloading Azure IP ranges...")

	if err := ipDataManagerAzure.ensureDataURI(); err != nil {
		return err
	}

	data := IpRangeDataAzure{}
	headers, err := util.DownloadJSONFromUrl(ipDataManagerAzure.DataURI, &data)
	if err != nil {
		return err
	}

	currentLastModified, err := time.Parse(time.RFC1123, headers.Get("Last-Modified"))
	if err != nil {
		err = util.ErrorWithInfo(err, "error parsing Date header")
		util.PrintErrorTrace(err)
		return err
	}
	signature := common.LastModifiedSignature(currentLastModified)

	if err := data.validate(); err != nil {
		return err
	}
	if err := util.WriteJSONFile(ipDataManagerAzure.DataFilePath, &data); err != nil {
		return err
	}

	ipDataManagerAzure.IpRange = data

	return cache.RecordUpdate(metadataManager, common.Azure, signature,
		fmt.Sprintf("Azure IP ranges updated [%s]", util.FormatToTimestamp(currentLastModified)))
}

func (ipDataManagerAzure *IpDataManagerAzure) SetUpdatePolicy(policy common.UpdatePolicy) {
	ipDataManagerAzure.UpdatePolicy = policy
}

func (m *IpDataManagerAzure) EnsureDataFile() error {
	m.IpRange = IpRangeDataAzure{}
	return cache.Ensure(cache.Config{
		Name:         "Azure",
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

func (m *IpDataManagerAzure) refresh() (bool, error) {
	expired, err := m.isExpired()
	if err != nil || !expired {
		return false, err
	}
	common.VerboseOutput("Azure IP ranges are outdated. Updating to the latest version...")
	return true, m.downloadData()
}

func (ipDataManagerAzure *IpDataManagerAzure) LoadIpData() (*IpRangeDataAzure, error) {
	if !ipDataManagerAzure.IpRange.IsEmpty() {
		return &ipDataManagerAzure.IpRange, nil
	}

	azureIpRangeData := IpRangeDataAzure{}
	ipDataFile, err := os.Open(ipDataManagerAzure.DataFilePath)
	if err != nil {
		return nil, util.ErrorWithInfo(err, "error loading data file")
	}
	defer ipDataFile.Close()

	err = util.ReadJSON(ipDataFile, &azureIpRangeData)
	if err != nil {
		return nil, util.ErrorWithInfo(err, "error reading data file")
	}

	if err := azureIpRangeData.validate(); err != nil {
		return nil, err
	}
	ipDataManagerAzure.IpRange = azureIpRangeData
	return &ipDataManagerAzure.IpRange, nil
}

var ipDataManagerAzure = &IpDataManagerAzure{
	DataFile:     DataFile,
	DataFilePath: DataFilePathAzure,
	IpRange:      IpRangeDataAzure{},
}
