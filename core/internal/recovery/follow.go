package recovery

import (
	"net"
	"slices"

	"styli/core/internal/settings"
)

// FollowLink is what a device saves to follow the new atrium in o: its key and
// where it answered. Only the key and the addresses change; the device keeps
// its vault and its sync state, and the new atrium's new epoch makes the next
// pass a full check. The addresses the person gave at pairing (a home name, a
// VPN name) are kept, since a new atrium on the same machine is reached the
// same way.
func FollowLink(old *settings.AtriumLink, o Offer) *settings.AtriumLink {
	var addrs []string
	if old != nil {
		addrs = slices.Clone(old.Addrs)
		if len(addrs) == 0 && old.Addr != "" {
			addrs = append(addrs, old.Addr)
		}
	}
	for _, a := range append([]string{o.Addr}, o.Addrs...) {
		if _, _, err := net.SplitHostPort(a); err == nil && !slices.Contains(addrs, a) {
			addrs = append(addrs, a)
		}
	}
	if len(addrs) > 8 {
		addrs = addrs[:8]
	}
	l := &settings.AtriumLink{ID: o.Atrium, Addr: o.Addr, Addrs: addrs}
	if old != nil {
		l.PairedAt = old.PairedAt
	}
	return l
}
