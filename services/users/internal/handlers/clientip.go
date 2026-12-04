package handlers

import (
	"net"
	"net/netip"
	"strings"

	connectrpc "connectrpc.com/connect"
)

const clientIPHeader = "X-Client-IP"

func clientIP(req connectrpc.AnyRequest) string {
	if custom := req.Header().Get(clientIPHeader); custom != "" {
		if ip := strings.TrimSpace(custom); ip != "" {
			return ip
		}
	}
	if forwarded := req.Header().Get("X-Forwarded-For"); forwarded != "" {
		first, _, _ := strings.Cut(forwarded, ",")
		if ip := strings.TrimSpace(first); ip != "" {
			return ip
		}
	}
	if real := req.Header().Get("X-Real-IP"); real != "" {
		return strings.TrimSpace(real)
	}
	host, _, err := net.SplitHostPort(req.Peer().Addr)
	if err == nil {
		return host
	}
	return req.Peer().Addr
}

func parseClientIP(req connectrpc.AnyRequest) netip.Addr {
	ip, err := netip.ParseAddr(clientIP(req))
	if err != nil {
		return netip.Addr{}
	}
	return ip.Unmap()
}
