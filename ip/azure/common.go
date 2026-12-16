package azure

import (
	"cloudip/common"
	"cloudip/util"
	"errors"
	"fmt"
	"github.com/PuerkitoBio/goquery"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var appDir = util.GetAppDir(common.AppName)

const DataFile = "azure.json"
const MetadataFile = ".metadata.json"

var dataURLClient = &http.Client{
	Timeout: 10 * time.Second,
}

func getDataUrl() (string, error) {
	resp, err := dataURLClient.Get("https://www.microsoft.com/en-us/download/details.aspx?id=56519")
	if err != nil {
		return "", fmt.Errorf("fetch Azure download page: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("fetch Azure download page: %s", resp.Status)
	}

	document, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return "", fmt.Errorf("parse Azure download page: %w", err)
	}
	href, ok := document.Find(`section[aria-label="download action"] a`).First().Attr("href")
	if !ok {
		return "", errors.New("Azure download link not found")
	}
	href = strings.TrimSpace(href)
	link, err := url.Parse(href)
	if err != nil || link.Hostname() == "" || (link.Scheme != "https" && link.Scheme != "http") {
		return "", errors.New("invalid Azure download URL")
	}
	return href, nil
}

var ProviderDirectory = fmt.Sprintf("%s/%s", appDir, "azure")
var DataFilePathAzure = fmt.Sprintf("%s/%s", ProviderDirectory, DataFile)
var MetadataFilePathAzure = fmt.Sprintf("%s/%s", ProviderDirectory, MetadataFile)
