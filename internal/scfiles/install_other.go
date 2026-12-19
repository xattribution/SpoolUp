//go:build !windows

package scfiles

// systemSources finds nothing: the game runs only on Windows.
func systemSources() sources { return sources{} }
