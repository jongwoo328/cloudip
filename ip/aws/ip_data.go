package aws

import (
	"cloudip/common"
	"cloudip/util"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

type IpDataManagerAws struct {
	DataURI      string
	DataFile     string
	DataFilePath string
	IpRange      IpRangeDataAws
	UpdatePolicy common.UpdatePolicy
}

type IpRangeDataAws struct {
	SyncToken  string `json:"syncToken"`
	CreateDate string `json:"createDate"`
	Prefixes   []struct {
		IpPrefix           string `json:"ip_prefix"`
		Region             string `json:"region"`
		Service            string `json:"service"`
		NetworkBorderGroup string `json:"network_border_group"`
	} `json:"prefixes"`
	Ipv6Prefixes []struct {
		Ipv6Prefix         string `json:"ipv6_prefix"`
		Region             string `json:"region"`
		Service            string `json:"service"`
		NetworkBorderGroup string `json:"network_border_group"`
	} `json:"ipv6_prefixes"`
}

func (ipRange IpRangeDataAws) IsEmpty() bool {
	return ipRange.SyncToken == "" &&
		ipRange.CreateDate == "" &&
		len(ipRange.Prefixes) == 0 &&
		len(ipRange.Ipv6Prefixes) == 0
}

func (ipDataManagerAws *IpDataManagerAws) GetSignatureUpstream() (string, error) {
	headers, err := util.GetHeadRequestHeader(ipDataManagerAws.DataURI)
	if err != nil {
		err = util.ErrorWithInfo(err, "error getting header from request")
		util.PrintErrorTrace(err)
		return "", err
	}

	signature, _, err := awsSignatureFromHeaders(headers)
	return signature, err
}

func (ipDataManagerAws *IpDataManagerAws) downloadData() error {
	common.VerboseOutput("Downloading AWS IP ranges...")
	if ipDataManagerAws.DataURI == "" {
		return errors.New("cannot get DataURI")
	}

	data := IpRangeDataAws{}
	headers, err := util.DownloadJSONFromUrl(ipDataManagerAws.DataURI, &data)
	if err != nil {
		return err
	}

	signature, currentLastModified, err := awsSignatureFromHeaders(headers)
	if err != nil {
		util.PrintErrorTrace(err)
		return err
	}

	if err := data.validate(); err != nil {
		return err
	}
	if err := util.WriteJSONFile(ipDataManagerAws.DataFilePath, &data); err != nil {
		return err
	}

	ipDataManagerAws.IpRange = data

	signatureExpired := metadataManager.IsSignatureExpired(signature)
	metadata := common.CloudMetadata{
		Type:        common.AWS,
		Signature:   signature,
		LastChecked: time.Now().Unix(),
	}
	if err := metadataManager.Write(&metadata); err != nil {
		err = util.ErrorWithInfo(err, "error writing metadata")
		util.PrintErrorTrace(err)
		return err
	}
	if signatureExpired {
		common.VerboseOutput(fmt.Sprintf("AWS IP ranges updated [%s]", util.FormatToTimestamp(currentLastModified)))
	}

	return nil
}

func (ipDataManagerAws *IpDataManagerAws) SetUpdatePolicy(policy common.UpdatePolicy) {
	ipDataManagerAws.UpdatePolicy = policy
}

func awsSignatureFromHeaders(headers http.Header) (string, time.Time, error) {
	currentLastModified, err := time.Parse(time.RFC1123, headers.Get("Last-Modified"))
	if err != nil {
		return "", time.Time{}, util.ErrorWithInfo(err, "error parsing Date header")
	}

	signature := strings.TrimSpace(headers.Get("ETag"))
	signature = strings.TrimPrefix(signature, "W/")
	signature = strings.Trim(signature, "\"")
	if signature == "" {
		signature = common.LastModifiedSignature(currentLastModified)
	}
	return signature, currentLastModified, nil
}

func (ipDataManagerAws *IpDataManagerAws) EnsureDataFile() error {
	if err := metadataManager.Ensure(); err != nil {
		return err
	}
	if err := metadataManager.Read(); err != nil {
		return err
	}

	exists, err := util.IsFileExists(ipDataManagerAws.DataFilePath)
	if err != nil {
		return err
	}
	if !exists {
		common.VerboseOutput("AWS IP ranges file does not exist.")
		if ipDataManagerAws.UpdatePolicy.NoUpdate {
			return errors.New("AWS IP ranges file does not exist and --no-update is enabled")
		}
		// Download the AWS IP ranges file
		err := ipDataManagerAws.downloadData()
		return err
	}

	ipDataManagerAws.IpRange = IpRangeDataAws{}
	policy := ipDataManagerAws.UpdatePolicy
	if policy.NoUpdate {
		common.VerboseOutput("AWS IP ranges update check skipped.")
		return nil
	}
	if _, err := ipDataManagerAws.LoadIpData(); err != nil {
		return common.RepairCache(err, ipDataManagerAws.downloadData)
	}
	if metadataManager.IsUpdateCheckFresh(time.Now(), policy.EffectiveTTL()) {
		common.VerboseOutput("AWS IP ranges update check skipped; cache is fresh.")
		return nil
	}

	expired, err := ipDataManagerAws.isExpired()
	if err != nil {
		return ipDataManagerAws.useCacheIfUpdateFails(err)
	}
	if expired {
		common.VerboseOutput("AWS IP ranges are outdated. Updating to the latest version...")
		// update the file
		err := ipDataManagerAws.downloadData()
		return ipDataManagerAws.useCacheIfUpdateFails(err)
	}
	if err := metadataManager.MarkChecked(time.Now()); err != nil {
		return ipDataManagerAws.useCacheIfUpdateFails(util.ErrorWithInfo(err, "error writing metadata"))
	}
	common.VerboseOutput("AWS IP ranges are up-to-date.")

	return nil
}

func (ipDataManagerAws *IpDataManagerAws) LoadIpData() (*IpRangeDataAws, error) {
	if !ipDataManagerAws.IpRange.IsEmpty() {
		return &ipDataManagerAws.IpRange, nil
	}

	awsIpRangeData := IpRangeDataAws{}
	ipDataFile, err := os.Open(ipDataManagerAws.DataFilePath)
	if err != nil {
		return nil, util.ErrorWithInfo(err, "error opening data file")
	}
	defer ipDataFile.Close()

	err = util.ReadJSON(ipDataFile, &awsIpRangeData)
	if err != nil {
		return nil, util.ErrorWithInfo(err, "error reading data file")
	}

	if err := awsIpRangeData.validate(); err != nil {
		return nil, err
	}
	ipDataManagerAws.IpRange = awsIpRangeData
	return &ipDataManagerAws.IpRange, nil
}

var ipDataManagerAws = &IpDataManagerAws{
	DataURI:      getDataUrl(),
	DataFile:     DataFile,
	DataFilePath: DataFilePathAws,
	IpRange:      IpRangeDataAws{},
}

func (m *IpDataManagerAws) useCacheIfUpdateFails(updateErr error) error {
	if updateErr == nil {
		return nil
	}
	if _, err := m.LoadIpData(); err != nil {
		return errors.Join(updateErr, err)
	}
	util.PrintErrorTrace(util.ErrorWithInfo(updateErr, "using cached AWS IP ranges"))
	return nil
}
