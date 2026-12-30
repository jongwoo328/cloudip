// Package cache coordinates IP range updates across providers.
package cache

import (
	"cloudip/common"
	"cloudip/util"
	"errors"
	"fmt"
	"time"
)

type Config struct {
	Name         string
	DataFilePath string
	Policy       common.UpdatePolicy
	Metadata     *common.MetadataManager

	// Exists overrides the single-file check for multi-file caches.
	Exists   func() (bool, error)
	Load     func() error
	Download func() error
	// Refresh reports whether new data was saved. Like Download, it records
	// the new signature after publishing the data file.
	Refresh func() (bool, error)
}

func (c Config) exists() (bool, error) {
	if c.Exists != nil {
		return c.Exists()
	}
	return util.IsFileExists(c.DataFilePath)
}

// Ensure prepares a usable cache. Offline initialization leaves parsing to
// the provider's normal load step and never touches metadata or the network.
func Ensure(c Config) error {
	if err := c.Metadata.PrepareForUpdate(c.Policy); err != nil {
		return err
	}
	exists, err := c.exists()
	if err != nil {
		return err
	}
	if !exists {
		common.VerboseOutput(c.Name + " IP ranges file does not exist.")
		if c.Policy.NoUpdate {
			return fmt.Errorf("%s IP ranges file does not exist and --no-update is enabled", c.Name)
		}
		return c.Download()
	}
	if c.Policy.NoUpdate {
		common.VerboseOutput(c.Name + " IP ranges update check skipped.")
		return nil
	}
	// A fresh timestamp does not guarantee the data file is still valid.
	if err := c.Load(); err != nil {
		return common.RepairCache(err, c.Download)
	}
	if c.Metadata.IsUpdateCheckFresh(time.Now(), c.Policy.EffectiveTTL()) {
		common.VerboseOutput(c.Name + " IP ranges update check skipped; cache is fresh.")
		return nil
	}
	updated, err := c.Refresh()
	if err != nil {
		return c.useCacheIfUpdateFails(err)
	}
	if updated {
		return nil
	}
	if err := c.Metadata.MarkChecked(time.Now()); err != nil {
		return c.useCacheIfUpdateFails(util.ErrorWithInfo(err, "error writing metadata"))
	}
	common.VerboseOutput(c.Name + " IP ranges are up-to-date.")
	return nil
}

func (c Config) useCacheIfUpdateFails(updateErr error) error {
	if err := c.Load(); err != nil {
		return errors.Join(updateErr, err)
	}
	util.PrintErrorTrace(util.ErrorWithInfo(updateErr, "using cached "+c.Name+" IP ranges"))
	return nil
}

// RecordUpdate runs only after the validated ranges have been saved atomically.
func RecordUpdate(md *common.MetadataManager, provider common.CloudProvider, signature, message string) error {
	changed := md.IsSignatureExpired(signature)
	if err := md.Write(&common.CloudMetadata{Type: provider, Signature: signature, LastChecked: time.Now().Unix()}); err != nil {
		err = util.ErrorWithInfo(err, "error writing metadata")
		util.PrintErrorTrace(err)
		return err
	}
	if changed {
		common.VerboseOutput(message)
	}
	return nil
}
