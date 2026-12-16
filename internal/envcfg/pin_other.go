//go:build !linux

package envcfg

// PinToIsland pins nothing off Linux (the island is a Linux cpuset).
func PinToIsland() bool { return false }
