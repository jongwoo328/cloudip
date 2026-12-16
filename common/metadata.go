package common

import (
	"cloudip/util"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

// PrepareForUpdate loads freshness information only when updates are allowed.
// Offline lookups need only the provider's range files.
func (m *MetadataManager) PrepareForUpdate(policy UpdatePolicy) error {
	if policy.NoUpdate {
		return nil
	}
	if err := m.Ensure(); err != nil {
		return err
	}
	return m.Read()
}

func (m *MetadataManager) Ensure() error {
	if m == nil || m.Metadata == nil {
		return errors.New("metadata is not initialized")
	}

	exists, err := util.IsFileExists(m.MetadataFilePath)
	if err != nil {
		return err
	}
	if !exists {
		VerboseOutput(fmt.Sprintf("Creating %s ...", m.ProviderDir))
		if err := os.MkdirAll(m.ProviderDir, 0755); err != nil {
			return util.ErrorWithInfo(err, "error creating provider directory")
		}

		err := m.Write(&CloudMetadata{
			Type:        m.Metadata.Type,
			Signature:   "",
			LastChecked: 0,
		})
		if err != nil {
			return util.ErrorWithInfo(err, "error writing metadata")
		}
	}
	return nil
}

func (m *MetadataManager) Read() error {
	metadataFile, err := os.Open(m.MetadataFilePath)
	if err != nil {
		return util.ErrorWithInfo(err, "error opening metadata file")
	}
	defer metadataFile.Close()

	err = util.ReadJSON(metadataFile, m.Metadata)
	if err != nil {
		return util.ErrorWithInfo(err, "error reading metadata file")
	}
	return nil
}

func (m *MetadataManager) Write(metadata *CloudMetadata) error {
	err := util.WriteJSONFile(m.MetadataFilePath, metadata)
	if err != nil {
		return util.ErrorWithInfo(err, "error writing metadata")
	}
	*m.Metadata = *metadata
	return nil
}

func (m *MetadataManager) IsSignatureExpired(signature string) bool {
	return signature != m.Metadata.Signature
}

func (m *MetadataManager) IsExpired(upstreamLastModified time.Time) bool {
	return m.IsSignatureExpired(LastModifiedSignature(upstreamLastModified))
}

func (m *MetadataManager) IsUpdateCheckFresh(now time.Time, ttl time.Duration) bool {
	if m.Metadata == nil || m.Metadata.LastChecked == 0 {
		return false
	}
	return !ShouldCheckUpdate(time.Unix(m.Metadata.LastChecked, 0), now, ttl)
}

func (m *MetadataManager) MarkChecked(now time.Time) error {
	if m.Metadata == nil {
		return errors.New("metadata is not initialized")
	}

	metadata := *m.Metadata
	metadata.LastChecked = now.Unix()
	return m.Write(&metadata)
}

func LastModifiedSignature(lastModified time.Time) string {
	return strconv.FormatInt(lastModified.Unix(), 10)
}
