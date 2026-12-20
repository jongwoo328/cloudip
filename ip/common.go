package ip

import (
	"cloudip/common"
)

// DefaultProviderOrder uses a snapshot of distinct IPv4 address counts,
// largest first, for both IPv4 and IPv6 lookups.
var DefaultProviderOrder = []common.CloudProvider{
	common.AWS,
	common.Azure,
	common.GCP,
	common.OCI,
	common.DigitalOcean,
	common.Cloudflare,
	common.Vultr,
}
