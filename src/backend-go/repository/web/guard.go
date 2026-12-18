// Package web is the tutor's web tools (PRD P-6, P-7; WP-5b, D-035):
// search through one of five providers, and fetching a page, directly or
// through a reader service. Every page fetch goes through the guard here,
// which is always on and not configurable.
package web

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

// The messages the admin's Test fetch and the tutor's tool result show.
const (
	MsgBlockedPrivate = "Blocked: private network address."
	MsgNotAllowed     = "Blocked: not in the allowed domains."
	MsgFullURL        = "Enter a full URL starting with https://."
	MsgRobots         = "Blocked: robots.txt does not allow this page."
	MsgTooManyHops    = "Blocked: more than 3 redirects."
)

// MaxRedirects is how many redirects a fetch follows, each checked again.
const MaxRedirects = 3

// BlockedError is a fetch the guard refused; its message is shown as it is.
type BlockedError struct{ Msg string }

func (e *BlockedError) Error() string { return e.Msg }

// IsBlocked reports whether err is the guard refusing a fetch.
func IsBlocked(err error) (*BlockedError, bool) {
	var b *BlockedError
	ok := errors.As(err, &b)
	return b, ok
}

// publicAddr reports whether a page may be fetched from ip: not loopback,
// private, link-local (cloud metadata 169.254.169.254), unique local,
// multicast or unspecified, in IPv4 or IPv6 (also IPv4 inside IPv6).
func publicAddr(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	for _, p := range reserved {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

// reserved are ranges netip has no predicate for: "this network", shared
// address space (carrier NAT), IETF protocol assignments, the
// documentation and benchmarking ranges, and the reserved class E.
var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("2001:db8::/32"),
}

// Resolver looks up a host's addresses (net.DefaultResolver in use; a fake
// in tests).
type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// guard is what one fetch may reach.
type guard struct {
	resolver Resolver
	// public decides an address; publicAddr except in tests, which serve
	// from 127.0.0.1.
	public  func(netip.Addr) bool
	allowed []string
}

// checkURL refuses a URL that is not http(s), has no host, or whose host
// is outside the allowed domains.
func (g *guard) checkURL(u *url.URL) error {
	if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return &BlockedError{Msg: MsgFullURL}
	}
	if len(g.allowed) > 0 && !MatchDomain(u.Hostname(), g.allowed) {
		return &BlockedError{Msg: MsgNotAllowed}
	}
	return nil
}

// dial resolves the host, refuses it if any address is not public, and
// connects to the address it checked, so DNS cannot answer differently
// between the check and the connection.
func (g *guard) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	var ips []netip.Addr
	if ip, perr := netip.ParseAddr(host); perr == nil {
		ips = []netip.Addr{ip}
	} else if ips, err = g.resolver.LookupNetIP(ctx, "ip", host); err != nil {
		return nil, fmt.Errorf("could not find %s", host)
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("could not find %s", host)
	}
	for _, ip := range ips {
		if !g.public(ip) {
			return nil, &BlockedError{Msg: MsgBlockedPrivate}
		}
	}
	d := net.Dialer{Timeout: 10 * time.Second}
	var last error
	for _, ip := range ips {
		c, err := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return c, nil
		}
		last = err
	}
	return nil, last
}

// client is an HTTP client that only reaches what the guard allows, and
// follows at most MaxRedirects redirects, each checked like the first.
func (g *guard) client(timeout time.Duration) *http.Client {
	tr := &http.Transport{
		Proxy:                 nil, // a proxy would dial for us, past the guard
		DialContext:           g.dial,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: timeout,
		MaxIdleConns:          4,
		IdleConnTimeout:       30 * time.Second,
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > MaxRedirects {
				return &BlockedError{Msg: MsgTooManyHops}
			}
			return g.checkURL(req.URL)
		},
	}
}

// MatchDomain reports whether host is one of domains or a subdomain of one.
func MatchDomain(host string, domains []string) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	for _, d := range domains {
		d = strings.ToLower(d)
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

// CleanDomain reads one line of a domain list: a bare host name such as
// example.com (no scheme, path or port). It returns "" for a line that is
// not one.
func CleanDomain(line string) string {
	d := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(line)), ".")
	if d == "" || len(d) > 253 || strings.ContainsAny(d, "/:@?# \t") || !strings.Contains(d, ".") {
		return ""
	}
	for _, label := range strings.Split(d, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return ""
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return ""
			}
		}
	}
	return d
}
