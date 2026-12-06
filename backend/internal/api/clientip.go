package api

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// defaultTrustedProxies applies when TRUSTED_PROXIES is not set: only a proxy
// on the same host. Forwarding headers from anyone else are ignored, since a
// client can put any address in them.
var defaultTrustedProxies = []string{"127.0.0.0/8", "::1/128"}

var trustedProxies = mustParsePrefixes(defaultTrustedProxies)

// InitTrustedProxies sets the proxies whose X-Forwarded-For and X-Real-IP
// headers are believed. value is a comma-separated list of addresses or CIDR
// ranges. When set is false the defaults apply; an empty value trusts no one.
func InitTrustedProxies(value string, set bool) error {
	if !set {
		trustedProxies = mustParsePrefixes(defaultTrustedProxies)
		return nil
	}
	var entries []string
	for _, e := range strings.Split(value, ",") {
		if e = strings.TrimSpace(e); e != "" {
			entries = append(entries, e)
		}
	}
	prefixes, err := parsePrefixes(entries)
	if err != nil {
		return err
	}
	trustedProxies = prefixes
	return nil
}

func parsePrefixes(entries []string) ([]netip.Prefix, error) {
	prefixes := make([]netip.Prefix, 0, len(entries))
	for _, e := range entries {
		if strings.Contains(e, "/") {
			p, err := netip.ParsePrefix(e)
			if err != nil {
				return nil, fmt.Errorf("invalid trusted proxy %q: %w", e, err)
			}
			prefixes = append(prefixes, p.Masked())
			continue
		}
		addr, err := netip.ParseAddr(e)
		if err != nil {
			return nil, fmt.Errorf("invalid trusted proxy %q: %w", e, err)
		}
		addr = addr.Unmap()
		prefixes = append(prefixes, netip.PrefixFrom(addr, addr.BitLen()))
	}
	return prefixes, nil
}

func mustParsePrefixes(entries []string) []netip.Prefix {
	prefixes, err := parsePrefixes(entries)
	if err != nil {
		panic(err)
	}
	return prefixes
}

func isTrustedProxy(addr netip.Addr) bool {
	addr = addr.Unmap()
	for _, p := range trustedProxies {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

func parseIP(s string) (netip.Addr, bool) {
	addr, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil {
		return netip.Addr{}, false
	}
	return addr.Unmap(), true
}

// clientIP returns the address of the client. Forwarding headers are only read
// when the connection comes from a trusted proxy. X-Forwarded-For is walked
// from the right, skipping trusted proxies, so entries a client prepended
// itself are never picked.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil {
		host = strings.TrimSpace(r.RemoteAddr)
	}
	remote, ok := parseIP(host)
	if !ok || !isTrustedProxy(remote) {
		return host
	}

	if xff := r.Header.Values("X-Forwarded-For"); len(xff) > 0 {
		hops := strings.Split(strings.Join(xff, ","), ",")
		for i := len(hops) - 1; i >= 0; i-- {
			addr, ok := parseIP(hops[i])
			if !ok {
				break
			}
			if !isTrustedProxy(addr) {
				return addr.String()
			}
		}
	}
	if addr, ok := parseIP(r.Header.Get("X-Real-IP")); ok {
		return addr.String()
	}
	return host
}
