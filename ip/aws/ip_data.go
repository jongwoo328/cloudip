package aws

import (
	"cloudip/common"
	"cloudip/ip/internal/cache"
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

	return cache.RecordUpdate(metadataManager, common.AWS, signature,
		fmt.Sprintf("AWS IP ranges updated [%s]", util.FormatToTimestamp(currentLastModified)))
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

func (m *IpDataManagerAws) EnsureDataFile() error {
	m.IpRange = IpRangeDataAws{}
	return cache.Ensure(cache.Config{
		Name:         "AWS",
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

func (m *IpDataManagerAws) refresh() (bool, error) {
	expired, err := m.isExpired()
	if err != nil || !expired {
		return false, err
	}
	common.VerboseOutput("AWS IP ranges are outdated. Updating to the latest version...")
	return true, m.downloadData()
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
