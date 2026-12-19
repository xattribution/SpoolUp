//go:build !windows

package app

import "errors"

// The Windows pieces (see sys_windows.go) do nothing elsewhere: the core is
// built for Windows, and other systems only run its tests.

func openURL(string) error                      { return errors.New("only on Windows") }
func setAutostart(bool) error                   { return errors.New("only on Windows") }
func networkStatus() netStatus                  { return netStatus{Firewall: "unknown"} }
func firewallFacts() fwFacts                    { return fwFacts{} }
func fixFirewall() error                        { return errors.New("only on Windows") }
func pickFolder(string, string) (string, error) { return "", errors.New("only on Windows") }
