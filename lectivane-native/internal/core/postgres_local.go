package core

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"syscall"
	"time"
)

func localPostgresIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsPrivate() || ip.IsLoopback()
}

// Select the mode before connecting. A connection error never relaxes TLS.
func localPostgresHost(host string) bool {
	if ip, err := netip.ParseAddr(host); err == nil {
		return localPostgresIP(ip)
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	return host != "" && (!strings.Contains(host, ".") || strings.HasSuffix(host, ".lan") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") ||
		strings.HasSuffix(host, ".home.arpa") || strings.HasSuffix(host, ".localhost"))
}

// Check the actual IP after DNS resolution on every new socket, including
// reconnects. A Docker alias alone cannot authorize a plaintext connection.
func checkLocalPostgresAddress(_ string, address string, _ syscall.RawConn) error {
	endpoint, err := netip.ParseAddrPort(address)
	if err != nil || !localPostgresIP(endpoint.Addr()) {
		return errors.New("PostgreSQL sans TLS exige une adresse locale ou privée")
	}
	return nil
}

type localPostgresDialer struct{ net.Dialer }

func newLocalPostgresDialer() *localPostgresDialer {
	return &localPostgresDialer{net.Dialer{Control: checkLocalPostgresAddress}}
}

func (d *localPostgresDialer) DialTimeout(network, address string, timeout time.Duration) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return d.DialContext(ctx, network, address)
}
