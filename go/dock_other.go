//go:build !darwin

package main

// hideDockIcon does nothing outside macOS (there is no Dock).
func hideDockIcon() {}
