package geo

import (
	"context"
	"net/netip"
)

type Location struct {
	CountryCode string
	City        string
}

type Locator interface {
	Locate(ctx context.Context, ip netip.Addr) (Location, error)
}

func Public(ip netip.Addr) bool {
	return ip.IsValid() &&
		!ip.IsPrivate() &&
		!ip.IsLoopback() &&
		!ip.IsLinkLocalUnicast() &&
		!ip.IsLinkLocalMulticast() &&
		!ip.IsUnspecified()
}
