package middleware

import (
	"log"
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/gin-gonic/gin"
)

// LegacyClientIP resolves a device or console client behind a trusted proxy.
type LegacyClientIP struct {
	proxies   []netip.Prefix
	configErr error
	header    string
}

func NewLegacyClientIP(trustedProxies, ipHeader string) LegacyClientIP {
	proxies, err := parseIPPrefixes(trustedProxies)
	if ipHeader == "" {
		ipHeader = "X-Real-IP"
	}
	return LegacyClientIP{proxies: proxies, configErr: err, header: ipHeader}
}

func (resolver LegacyClientIP) Resolve(request *http.Request) netip.Addr {
	host, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil {
		host = request.RemoteAddr
	}
	peer, _ := netip.ParseAddr(host)
	address := peer.Unmap()
	if forwarded := request.Header.Get(resolver.header); forwarded != "" && ipInPrefixes(address, resolver.proxies) {
		address, _ = netip.ParseAddr(strings.TrimSpace(forwarded))
	}
	return address.Unmap()
}

// Allowlist applies the configured Java route IP restrictions in Go.
func (resolver LegacyClientIP) Allowlist(allowed string) gin.HandlerFunc {
	if strings.TrimSpace(allowed) == "" {
		return func(c *gin.Context) { c.Next() }
	}
	allowedNets, allowErr := parseIPPrefixes(allowed)
	if allowErr != nil || resolver.configErr != nil {
		log.Printf("[legacy-ip] invalid IP restrictions: allowed=%v proxies=%v", allowErr, resolver.configErr)
		return func(c *gin.Context) { c.AbortWithStatus(http.StatusForbidden) }
	}
	return func(c *gin.Context) {
		if !ipInPrefixes(resolver.Resolve(c.Request), allowedNets) {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		c.Next()
	}
}

func parseIPPrefixes(list string) ([]netip.Prefix, error) {
	var prefixes []netip.Prefix
	for value := range strings.SplitSeq(list, ",") {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if address, err := netip.ParseAddr(value); err == nil {
			address = address.Unmap()
			prefixes = append(prefixes, netip.PrefixFrom(address, address.BitLen()))
			continue
		}
		prefix, err := netip.ParsePrefix(value)
		if err != nil {
			return nil, err
		}
		prefixes = append(prefixes, prefix)
	}
	return prefixes, nil
}

func ipInPrefixes(address netip.Addr, prefixes []netip.Prefix) bool {
	for _, prefix := range prefixes {
		if prefix.Contains(address) {
			return true
		}
	}
	return false
}
