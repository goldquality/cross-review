//go:build !linux

package main

// glass — окно у трея матовое: на macOS и Windows систему просят размыть то, что под окном.
const glass = true

func prepareDesktop() {}
