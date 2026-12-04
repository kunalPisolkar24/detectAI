package geo

import (
	"context"
	"fmt"
	"net/netip"

	ipgeolocation "github.com/IPGeolocation/ip-geolocation-go-sdk/v2"
)

type IPGeolocation struct {
	client *ipgeolocation.Client
}

func NewIPGeolocation(apiKey string) (*IPGeolocation, error) {
	client, err := ipgeolocation.NewClient(&ipgeolocation.Config{APIKey: apiKey})
	if err != nil {
		return nil, fmt.Errorf("geo: create ipgeolocation client: %w", err)
	}
	return &IPGeolocation{client: client}, nil
}

func (l *IPGeolocation) Close() {
	l.client.Close()
}

func (l *IPGeolocation) Locate(ctx context.Context, ip netip.Addr) (Location, error) {
	if !Public(ip) {
		return Location{}, nil
	}

	response, err := l.client.LookupIPGeolocation(ctx, &ipgeolocation.LookupRequest{
		IP:     ip.String(),
		Fields: []string{"location.country_code2", "location.city"},
	})
	if err != nil {
		return Location{}, fmt.Errorf("geo: lookup %s: %w", ip, err)
	}

	var location Location
	if response == nil || response.Data == nil || response.Data.Location == nil {
		return location, nil
	}
	if code := response.Data.Location.CountryCode2; code != nil {
		location.CountryCode = *code
	}
	if city := response.Data.Location.City; city != nil {
		location.City = *city
	}
	return location, nil
}
