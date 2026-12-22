//go:build !linux

package updater

func SystemInstall() bool { return false }

func InstalledVersion() string { return "" }
