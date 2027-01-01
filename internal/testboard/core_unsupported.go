//go:build scheduler.cores && !(rp2040 || rp2350 || esp32 || esp32s3 || esp32p4)

package testboard

// There is no verified physical core ID API for this target.
var _ = unsupportedCoresTargetRequiresPhysicalCoreID
