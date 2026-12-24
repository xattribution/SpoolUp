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
	"runtime"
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
	return hidden(exec.Command("reg.exe", "add", runKey, "/v", "SpoolUp", "/t", "REG_SZ", "/d", `"`+exe+`" --background`, "/f")).Run()
}

// networkScript lists the categories of the connected networks, the firewall
// profiles that are on, and the inbound rules for SpoolUp's executable.
const networkScript = `& {
  param($exe)
  $profiles = @(Get-NetConnectionProfile -ErrorAction SilentlyContinue)
  $cats = @($profiles | ForEach-Object { "$($_.NetworkCategory)" })
  $names = @($profiles | ForEach-Object { "$($_.Name)" })
  $on = @(Get-NetFirewallProfile -ErrorAction SilentlyContinue | Where-Object { $_.Enabled -eq $true } | ForEach-Object { "$($_.Name)" })
  $rules = @(Get-NetFirewallApplicationFilter -Program $exe -ErrorAction SilentlyContinue | Get-NetFirewallRule -ErrorAction SilentlyContinue |
    Where-Object { "$($_.Enabled)" -eq 'True' -and "$($_.Direction)" -eq 'Inbound' } |
    ForEach-Object { @{ action = "$($_.Action)"; profile = "$($_.Profile)" } })
  @{ categories = $cats; names = $names; enabled = $on; rules = $rules } | ConvertTo-Json -Compress -Depth 3
}`

// networkStatus reports whether a connected network is Public, whether the
// firewall lets decks reach SpoolUp ("ok", "blocked" or "unknown"), and the
// network's name as Windows shows it.
func networkStatus() netStatus {
	ns, _ := networkCheck()
	return ns
}

// firewallFacts is the start-up check for a quiet first start (quiet.go).
func firewallFacts() fwFacts {
	_, f := networkCheck()
	return f
}

func networkCheck() (netStatus, fwFacts) {
	unknown := netStatus{Firewall: "unknown"}
	exe, err := os.Executable()
	if err != nil {
		return unknown, fwFacts{}
	}
	quoted := "'" + strings.ReplaceAll(exe, "'", "''") + "'"
	out, err := hidden(exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-Command", networkScript+" "+quoted)).Output()
	if err != nil {
		return unknown, fwFacts{}
	}
	var r struct {
		Categories []string `json:"categories"`
		Names      []string `json:"names"`
		Enabled    []string `json:"enabled"`
		Rules      []struct {
			Action  string `json:"action"`
			Profile string `json:"profile"`
		} `json:"rules"`
	}
	if json.Unmarshal(out, &r) != nil {
		return unknown, fwFacts{}
	}
	public, fw := judgeNetwork(r.Categories, r.Enabled, ruleList(r.Rules))
	return netStatus{Public: public, Firewall: fw, Name: networkName(r.Categories, r.Names), hasRule: len(r.Rules) > 0},
		fwFacts{Known: true, On: len(r.Enabled) > 0, Rule: len(r.Rules) > 0}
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
// blocks SpoolUp and allow it from the local network, whatever Windows calls
// that network (most home networks are Public). Only the player's click on the Bridge calls it.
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
		`" enable=yes profile=any remoteip=localsubnet`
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
			return errors.New("Windows didn't allow it. Try again and choose Yes in the Windows prompt")
		}
		return errors.New("Windows couldn't run the firewall command")
	}
	return nil
}

// ---------- the folder picker ----------

var (
	ole32                   = syscall.NewLazyDLL("ole32.dll")
	user32                  = syscall.NewLazyDLL("user32.dll")
	procCoInitializeEx      = ole32.NewProc("CoInitializeEx")
	procCoUninitialize      = ole32.NewProc("CoUninitialize")
	procCoTaskMemFree       = ole32.NewProc("CoTaskMemFree")
	procSHBrowseForFolderW  = shell32.NewProc("SHBrowseForFolderW")
	procSHGetPathFromIDList = shell32.NewProc("SHGetPathFromIDListW")
	procGetForegroundWindow = user32.NewProc("GetForegroundWindow")
)

// browseInfo is BROWSEINFOW.
type browseInfo struct {
	Owner       uintptr
	Root        uintptr
	DisplayName *uint16
	Title       *uint16
	Flags       uint32
	Callback    uintptr
	LParam      uintptr
	Image       int32
}

const (
	bifReturnOnlyFSDirs  = 0x0001
	bifNewDialogStyle    = 0x0040
	bifNoNewFolderButton = 0x0200
	coinitApartment      = 0x2
)

// pickFolder shows Windows' folder picker on top of the window in front (the
// Bridge, whose button the player just clicked) and returns the folder
// chosen, or errCanceled. The shell's dialog wants its own COM apartment, so
// it runs on a thread of its own.
func pickFolder(title, _ string) (string, error) {
	type result struct {
		dir string
		err error
	}
	done := make(chan result, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if r, _, _ := procCoInitializeEx.Call(0, coinitApartment); int32(r) < 0 {
			done <- result{err: errors.New("COM didn't start")}
			return
		}
		defer procCoUninitialize.Call()
		name := make([]uint16, 260)
		t, _ := syscall.UTF16PtrFromString(title)
		owner, _, _ := procGetForegroundWindow.Call()
		bi := browseInfo{Owner: owner, DisplayName: &name[0], Title: t,
			Flags: bifReturnOnlyFSDirs | bifNewDialogStyle | bifNoNewFolderButton}
		pidl, _, _ := procSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
		if pidl == 0 {
			done <- result{err: errCanceled}
			return
		}
		defer procCoTaskMemFree.Call(pidl)
		buf := make([]uint16, 32768)
		if r, _, _ := procSHGetPathFromIDList.Call(pidl, uintptr(unsafe.Pointer(&buf[0]))); r == 0 {
			// Not a folder on disk (a library, "This PC").
			done <- result{err: errCanceled}
			return
		}
		done <- result{dir: syscall.UTF16ToString(buf)}
	}()
	r := <-done
	return r.dir, r.err
}
