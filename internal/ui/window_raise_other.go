//go:build !linux

package ui

func raiseCurrentProcessWindow() bool { return false }
