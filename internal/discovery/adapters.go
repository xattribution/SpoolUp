package discovery

import (
	"net"
	"regexp"
	"sort"
	"strings"
)

// Adapter is one IPv4 address on a network adapter that is up.
type Adapter struct {
	Name    string // Windows' name for the adapter ("Wi-Fi", "vEthernet (WSL)")
	IP      net.IP // 4 bytes
	Mask    net.IPMask
	Virtual bool // a VPN, virtual machine or similar: tablets usually can't reach it
	Default bool // carries the default route
	// Multicast is false for adapters that can't do multicast (some VPNs).
	Multicast bool
}

// virtualAdapter matches the names of adapters a tablet can't be on: VPNs,
// virtual machines, WSL and Docker ("vEthernet (WSL)", "NordLynx",
// "Tailscale", ...). The same list as SpoolUp 2.
var virtualAdapter = regexp.MustCompile("(?i)" + strings.Join([]string{
	"vEthernet", "WSL", "Hyper-V", "VirtualBox", "VMware", "VMnet", "Docker", "Loopback", "Bluetooth",
	"Tailscale", "ZeroTier", "Hamachi", "NordLynx", "Nord", "Proton", "WireGuard", "OpenVPN", "TAP-", "Wintun",
	"Mullvad", "ExpressVPN", "Surfshark", "PIA", "CyberGhost", "Windscribe", "Cisco", "AnyConnect",
	"Fortinet", "FortiClient", "GlobalProtect", "PANGP", "Juniper", "Pulse", "SonicWall", "Radmin", "VPN",
}, "|"))

// IsVirtual reports whether an adapter name looks like a VPN or virtual one.
func IsVirtual(name string) bool { return virtualAdapter.MatchString(name) }

// Adapters lists this PC's IPv4 addresses on adapters that are up, leaving
// out loopback and link-local (169.254.x.x) ones, best first (see LANAddrs).
func Adapters() []Adapter {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	def := defaultRouteIP()
	var list []Adapter
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipn.IP.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() {
				continue
			}
			mask := ipn.Mask
			if len(mask) == net.IPv6len {
				mask = mask[12:]
			}
			list = append(list, Adapter{
				Name:      ifc.Name,
				IP:        ip4,
				Mask:      mask,
				Virtual:   IsVirtual(ifc.Name),
				Default:   def != nil && def.Equal(ip4),
				Multicast: ifc.Flags&net.FlagMulticast != 0,
			})
		}
	}
	sortAdapters(list)
	return list
}

// sortAdapters puts the address a tablet most likely shares first: real
// adapters before virtual ones, the default route's first, then home network
// ranges (192.168.x.x, then 10.x.x.x, then 172.16-31.x.x).
func sortAdapters(list []Adapter) {
	rank := func(a Adapter) int {
		r := 0
		if a.Virtual {
			r += 10
		}
		switch ip := a.IP.To4(); {
		case a.Default && !a.Virtual:
			r -= 1
		case ip[0] == 192 && ip[1] == 168:
		case ip[0] == 10:
			r += 1
		case ip[0] == 172 && ip[1]&0xf0 == 16:
			r += 2
		default:
			r += 3
		}
		return r
	}
	sort.SliceStable(list, func(i, j int) bool { return rank(list[i]) < rank(list[j]) })
}

// LANAddrs returns this PC's LAN addresses, best first: the one for the QR
// code is LANAddrs()[0]. Virtual adapters come last but are included.
func LANAddrs() []net.IP {
	var out []net.IP
	for _, a := range Adapters() {
		out = append(out, a.IP)
	}
	return out
}

// defaultRouteIP is the local address Windows would use to reach the
// internet. Connecting a UDP socket only consults the routing table; no
// packet is sent. The address is TEST-NET-1, so even a stray packet would go
// nowhere.
func defaultRouteIP() net.IP {
	c, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return nil
	}
	defer c.Close()
	if ua, ok := c.LocalAddr().(*net.UDPAddr); ok {
		return ua.IP.To4()
	}
	return nil
}
