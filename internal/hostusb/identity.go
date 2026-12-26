package hostusb

// Supported identifies the CDC USB IDs used by the RP2 Pico targets and the
// UNO R4 WiFi target with TinyGo's default USB descriptors.
func Supported(vid, pid string) bool {
	return vid == "2e8a" && pid == "000a" || vid == "2341" && pid == "1002"
}
