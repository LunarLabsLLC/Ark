package egress

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
)

const (
	connectTimeout  = 10 * time.Second
	exchangeTimeout = 30 * time.Second
	maxHeaderBytes  = 64 << 10
	maxAnswerBytes  = 1 << 20
)

type Network struct {
	Lookup func(ctx context.Context, host string) ([]netip.Addr, error)
	Dial   func(ctx context.Context, to netip.AddrPort) (net.Conn, error)
	Own    func() ([]net.Addr, error)
	Roots  *x509.CertPool
}

func Internet() Network {
	dialer := &net.Dialer{Timeout: connectTimeout}
	return Network{
		Lookup: func(ctx context.Context, host string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		},
		Dial: func(ctx context.Context, to netip.AddrPort) (net.Conn, error) {
			return dialer.DialContext(ctx, "tcp", to.String())
		},
		Own: net.InterfaceAddrs,
	}
}

type Rules struct {
	Private  []string
	Internal func() []string
}

type client struct {
	network   Network
	rules     Rules
	transport *http.Transport
}

func NewClient(network Network, rules Rules) *http.Client {
	c := &client{network: network, rules: rules}
	c.transport = &http.Transport{
		DialContext:            c.dial,
		TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: network.Roots},
		TLSHandshakeTimeout:    connectTimeout,
		MaxResponseHeaderBytes: maxHeaderBytes,
		DisableCompression:     true,
		DisableKeepAlives:      true,
	}
	return &http.Client{
		Timeout:       exchangeTimeout,
		Transport:     c,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func Usable(address *url.URL) bool {
	return address.Scheme == "https" && address.Hostname() != "" && address.User == nil
}

func (c *client) RoundTrip(r *http.Request) (*http.Response, error) {
	if !Usable(r.URL) {
		if r.Body != nil {
			_ = r.Body.Close()
		}
		return nil, fault.New("only https addresses without a user are allowed")
	}
	response, err := c.transport.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	response.Body = http.MaxBytesReader(nil, response.Body, maxAnswerBytes)
	return response, nil
}

func (c *client) dial(ctx context.Context, _, address string) (net.Conn, error) {
	host, portText, err := net.SplitHostPort(address)
	if err != nil {
		return nil, fault.New("the address has no port")
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil || port == 0 {
		return nil, fault.New("the address has no usable port")
	}
	found, err := c.resolve(ctx, host)
	if err != nil {
		return nil, err
	}
	internal, err := c.internal(ctx)
	if err != nil {
		return nil, err
	}
	listed := slices.Contains(c.rules.Private, strings.ToLower(net.JoinHostPort(host, portText)))
	targets := make([]netip.AddrPort, len(found))
	for i, ip := range found {
		if targets[i] = netip.AddrPortFrom(ip, uint16(port)); !allowed(ip, listed) || slices.Contains(internal, targets[i]) {
			return nil, fault.New("the name leads to an address that Ark never connects to, or that the operator did not list")
		}
	}
	if err := c.notOwn(found); err != nil {
		return nil, err
	}
	for _, target := range targets {
		conn, dialErr := c.network.Dial(ctx, target)
		if dialErr == nil {
			return conn, nil
		}
		err = dialErr
	}
	return nil, fault.Wrap("connect", err)
}

func (c *client) resolve(ctx context.Context, host string) ([]netip.Addr, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{ip.Unmap()}, nil
	}
	found, err := c.network.Lookup(ctx, host)
	if err != nil {
		return nil, fault.Wrap("find the host", err)
	}
	if len(found) == 0 {
		return nil, fault.New("the host name has no address")
	}
	for i := range found {
		found[i] = found[i].Unmap()
	}
	return found, nil
}

func (c *client) internal(ctx context.Context) ([]netip.AddrPort, error) {
	var out []netip.AddrPort
	if c.rules.Internal == nil {
		return out, nil
	}
	for _, address := range c.rules.Internal() {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, fault.New("an internal address of Ark has no port")
		}
		number, err := strconv.ParseUint(port, 10, 16)
		if err != nil {
			return nil, fault.New("an internal address of Ark has no usable port")
		}
		if host == "" {
			continue
		}
		found, err := c.resolve(ctx, host)
		if err != nil {
			return nil, fault.Wrap("find an internal host of Ark", err)
		}
		for _, ip := range found {
			out = append(out, netip.AddrPortFrom(ip, uint16(number)))
		}
	}
	return out, nil
}

func (c *client) notOwn(found []netip.Addr) error {
	own, err := c.network.Own()
	if err != nil {
		return fault.Wrap("read the addresses of this machine", err)
	}
	for _, address := range own {
		network, ok := address.(*net.IPNet)
		if !ok {
			continue
		}
		if ip, ok := netip.AddrFromSlice(network.IP); ok && slices.Contains(found, ip.Unmap()) {
			return fault.New("the name leads to this machine")
		}
	}
	return nil
}
