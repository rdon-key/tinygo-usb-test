//go:build !scheduler.cores

package testboard

func Core() uint32 { return 0 }
