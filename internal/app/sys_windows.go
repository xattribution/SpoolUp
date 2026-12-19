//go:build windows

package app

// The few things the core asks Windows directly: open a page in the default
// browser, start with Windows, and check or fix the network and firewall.
// Each runs a Windows tool rather than calling into the system, which keeps
// it small and readable; the slow ones are cached by their callers.

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"unsafe"
)

const createNoWindow = 0x08000000

func hidden(cmd *exec.Cmd) *exec.Cmd {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	return cmd
}

func openURL(u string) error {
	return hidden(exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", u)).Start()
}

const runKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

// setAutostart adds or removes SpoolUp in the player's Run key (their own
// account only; no administrator rights).
func setAutostart(on bool) error {
	if !on {
		err := hidden(exec.Command("reg.exe", "delete", runKey, "/v", "SpoolUp", "/f")).Run()
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return nil // it wasn't there
		}
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return hidden(exec.Command("reg.exe", "add", runKey, "/v", "SpoolUp", "/t", "REG_SZ", "/d", `"`+exe+`" --no-window`, "/f")).Run()
}

// networkScript lists the categories of the connected networks, the firewall
// profiles that are on, and the inbound rules for SpoolUp's executable.
const networkScript = `& {
  param($exe)
  $cats = @(Get-NetConnectionProfile -ErrorAction SilentlyContinue | ForEach-Object { "$($_.NetworkCategory)" })
  $on = @(Get-NetFirewallProfile -ErrorAction SilentlyContinue | Where-Object { $_.Enabled -eq $true } | ForEach-Object { "$($_.Name)" })
  $rules = @(Get-NetFirewallApplicationFilter -Program $exe -ErrorAction SilentlyContinue | Get-NetFirewallRule -ErrorAction SilentlyContinue |
    Where-Object { "$($_.Enabled)" -eq 'True' -and "$($_.Direction)" -eq 'Inbound' } |
    ForEach-Object { @{ action = "$($_.Action)"; profile = "$($_.Profile)" } })
  @{ categories = $cats; enabled = $on; rules = $rules } | ConvertTo-Json -Compress -Depth 3
}`

// networkStatus reports whether a connected network is Public, and whether
// the firewall lets decks reach SpoolUp: "ok", "blocked" or "unknown".
func networkStatus() (public bool, firewall string) {
	exe, err := os.Executable()
	if err != nil {
		return false, "unknown"
	}
	quoted := "'" + strings.ReplaceAll(exe, "'", "''") + "'"
	out, err := hidden(exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-Command", networkScript+" "+quoted)).Output()
	if err != nil {
		return false, "unknown"
	}
	var r struct {
		Categories []string `json:"categories"`
		Enabled    []string `json:"enabled"`
		Rules      []struct {
			Action  string `json:"action"`
			Profile string `json:"profile"`
		} `json:"rules"`
	}
	if json.Unmarshal(out, &r) != nil {
		return false, "unknown"
	}
	return judgeNetwork(r.Categories, r.Enabled, ruleList(r.Rules))
}

func ruleList(in []struct {
	Action  string `json:"action"`
	Profile string `json:"profile"`
}) []fwRule {
	out := make([]fwRule, len(in))
	for i, r := range in {
		out[i] = fwRule{r.Action, r.Profile}
	}
	return out
}

// fixFirewall asks Windows (one elevation prompt) to drop any rule that
// blocks SpoolUp and allow it from the local network on Private and Public
// networks. Only the player's click on the Bridge calls it.
func fixFirewall() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if strings.ContainsAny(exe, `"&|<>^%`) {
		return errors.New("SpoolUp's folder has characters the firewall command can't take; add the rule by hand")
	}
	args := `/c netsh advfirewall firewall delete rule name=all dir=in program="` + exe + `" & ` +
		`netsh advfirewall firewall add rule name="SpoolUp" dir=in action=allow program="` + exe +
		`" enable=yes profile=private,public remoteip=localsubnet`
	return shellExecute("runas", "cmd.exe", args)
}

var (
	shell32           = syscall.NewLazyDLL("shell32.dll")
	procShellExecuteW = shell32.NewProc("ShellExecuteW")
)

func shellExecute(verb, file, args string) error {
	v, _ := syscall.UTF16PtrFromString(verb)
	f, _ := syscall.UTF16PtrFromString(file)
	a, _ := syscall.UTF16PtrFromString(args)
	const swHide = 0
	r, _, _ := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(f)), uintptr(unsafe.Pointer(a)), 0, swHide)
	if r <= 32 {
		if r == 5 { // SE_ERR_ACCESSDENIED: the player said no
			return errors.New("Windows didn't allow the change")
		}
		return errors.New("Windows couldn't run the firewall command")
	}
	return nil
}
