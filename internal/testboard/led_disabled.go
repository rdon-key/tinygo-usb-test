//go:build !testled

package testboard

const Enabled = false

func Init()          {}
func InitHeartbeat() {}
func Set(LED, bool)  {}
