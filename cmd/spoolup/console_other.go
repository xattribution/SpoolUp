//go:build !windows

package main

func useConsole(bool)    {}
func stderrUsable() bool { return true }
