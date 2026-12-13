package azure

import (
	"cloudip/common"
	"cloudip/util"
	"errors"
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

	dataURI := getDataUrl()
	if dataURI == "" {
		return errors.New("cannot get DataURI")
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

	signatureExpired := metadataManager.IsSignatureExpired(signature)
	metadata := common.CloudMetadata{
		Type:        common.Azure,
		Signature:   signature,
		LastChecked: time.Now().Unix(),
	}
	if err := metadataManager.Write(&metadata); err != nil {
		err = util.ErrorWithInfo(err, "error writing metadata")
		util.PrintErrorTrace(err)
		return err
	}
	if signatureExpired {
		common.VerboseOutput(fmt.Sprintf("Azure IP ranges updated [%s]", util.FormatToTimestamp(currentLastModified)))
	}

	return nil
}

func (ipDataManagerAzure *IpDataManagerAzure) SetUpdatePolicy(policy common.UpdatePolicy) {
	ipDataManagerAzure.UpdatePolicy = policy
}

func (ipDataManagerAzure *IpDataManagerAzure) EnsureDataFile() error {
	if err := metadataManager.Ensure(); err != nil {
		return err
	}
	if err := metadataManager.Read(); err != nil {
		return err
	}

	exists, err := util.IsFileExists(ipDataManagerAzure.DataFilePath)
	if err != nil {
		return err
	}
	if !exists {
		common.VerboseOutput("Azure IP ranges file does not exist.")
		if ipDataManagerAzure.UpdatePolicy.NoUpdate {
			return errors.New("Azure IP ranges file does not exist and --no-update is enabled")
		}
		err := ipDataManagerAzure.downloadData()
		return err
	}

	ipDataManagerAzure.IpRange = IpRangeDataAzure{}
	policy := ipDataManagerAzure.UpdatePolicy
	if policy.NoUpdate {
		common.VerboseOutput("Azure IP ranges update check skipped.")
		return nil
	}
	if _, err := ipDataManagerAzure.LoadIpData(); err != nil {
		return common.RepairCache(err, ipDataManagerAzure.downloadData)
	}
	if metadataManager.IsUpdateCheckFresh(time.Now(), policy.EffectiveTTL()) {
		common.VerboseOutput("Azure IP ranges update check skipped; cache is fresh.")
		return nil
	}

	expired, err := ipDataManagerAzure.isExpired()
	if err != nil {
		return ipDataManagerAzure.useCacheIfUpdateFails(err)
	}
	if expired {
		common.VerboseOutput("Azure IP ranges are outdated. Updating to the latest version...")
		err := ipDataManagerAzure.downloadData()
		return ipDataManagerAzure.useCacheIfUpdateFails(err)
	}
	if err := metadataManager.MarkChecked(time.Now()); err != nil {
		return ipDataManagerAzure.useCacheIfUpdateFails(util.ErrorWithInfo(err, "error writing metadata"))
	}
	common.VerboseOutput("Azure IP ranges are up-to-date.")

	return nil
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

func (m *IpDataManagerAzure) useCacheIfUpdateFails(updateErr error) error {
	if updateErr == nil {
		return nil
	}
	if _, err := m.LoadIpData(); err != nil {
		return errors.Join(updateErr, err)
	}
	util.PrintErrorTrace(util.ErrorWithInfo(updateErr, "using cached Azure IP ranges"))
	return nil
}
