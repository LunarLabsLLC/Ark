package link

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/LunarLabsLLC/Ark/packages/contracts/agentapi"
)

const (
	pollTime  = agentapi.LongestWait + 15*time.Second
	otherTime = 30 * time.Second
)

var ErrOther = errors.New("the server at this address is not the Ark that made the token, or the clock of this machine is wrong")

type Refusal struct {
	Status int    `json:"status"`
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

func (r *Refusal) Error() string { return fmt.Sprintf("Ark refused with %d %s", r.Status, r.Code) }

func Refused(err error, codes ...string) bool {
	refusal, known := errors.AsType[*Refusal](err)
	return known && slices.Contains(codes, refusal.Code)
}

func Unacceptable(err error) bool {
	refusal, known := errors.AsType[*Refusal](err)
	return known && (refusal.Status == http.StatusRequestEntityTooLarge || refusal.Status == http.StatusUnprocessableEntity)
}

func Expired(err error) bool {
	alert, known := errors.AsType[*net.OpError](err)
	return Refused(err, "certificate_expired") || known && alert.Op == "remote error" && alert.Err.Error() == "tls: expired certificate"
}

type Client struct {
	address     string
	http        *http.Client
	certificate atomic.Pointer[tls.Certificate]
}

func ReadAddress(typed string) (string, error) {
	address, err := url.Parse(typed)
	if err != nil || address.Scheme != "https" || address.Hostname() == "" || address.User != nil || strings.Trim(address.Path, "/") != "" ||
		address.RawQuery != "" || address.Fragment != "" {
		return "", errors.New("the address must be the one that Ark shows beside the token, such as https://ark.example.com:8443")
	}
	return "https://" + address.Host, nil
}

func New(address string, authority agentapi.Pin, certificate *tls.Certificate) (*Client, error) {
	at, err := url.Parse(address)
	if err != nil {
		return nil, errors.New("the address of Ark cannot be read")
	}
	c := &Client{address: address}
	c.certificate.Store(certificate)
	settings := &tls.Config{
		MinVersion: tls.VersionTLS13, InsecureSkipVerify: true,
		VerifyConnection: func(state tls.ConnectionState) error { return verify(state, authority, at.Hostname()) },
		GetClientCertificate: func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
			if held := c.certificate.Load(); held != nil {
				return held, nil
			}
			return &tls.Certificate{}, nil
		},
	}
	c.http = &http.Client{
		Transport: &http.Transport{
			DialContext: dial, TLSClientConfig: settings, TLSHandshakeTimeout: 10 * time.Second, IdleConnTimeout: 90 * time.Second,
			MaxIdleConns: 2, MaxResponseHeaderBytes: 64 << 10, DisableCompression: true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return c, nil
}

func dial(ctx context.Context, network, address string) (net.Conn, error) {
	conn, err := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, network, address)
	if err != nil {
		return nil, err
	}
	if tcp, ok := conn.(*net.TCPConn); ok {
		if err := tcp.SetLinger(0); err != nil {
			return nil, errors.Join(err, conn.Close())
		}
	}
	return conn, nil
}

func verify(state tls.ConnectionState, authority agentapi.Pin, host string) error {
	pinned := slices.IndexFunc(state.PeerCertificates, func(c *x509.Certificate) bool {
		return c.IsCA && agentapi.PinOf(c.RawSubjectPublicKeyInfo) == authority
	})
	if pinned < 1 {
		return ErrOther
	}
	roots := x509.NewCertPool()
	roots.AddCert(state.PeerCertificates[pinned])
	if _, err := state.PeerCertificates[0].Verify(x509.VerifyOptions{Roots: roots, DNSName: host, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}); err != nil {
		return ErrOther
	}
	return nil
}

func (c *Client) Replace(certificate *tls.Certificate) {
	c.certificate.Store(certificate)
	c.http.CloseIdleConnections()
}

func (c *Client) Certificate() *tls.Certificate { return c.certificate.Load() }

func (c *Client) Enroll(ctx context.Context, in agentapi.Enrollment) (out agentapi.Enrolled, err error) {
	err = c.call(ctx, otherTime, http.MethodPost, agentapi.Enroll, "", in, &out)
	return out, err
}

func (c *Client) Renew(ctx context.Context, shown string, in agentapi.Renewal) (out agentapi.Renewed, err error) {
	err = c.call(ctx, otherTime, http.MethodPost, agentapi.Renew, shown, in, &out)
	return out, err
}

func (c *Client) Orders(ctx context.Context, shown string, after int64) (out agentapi.OrderList, err error) {
	err = c.call(ctx, pollTime, http.MethodGet, agentapi.Orders+"?after="+strconv.FormatInt(after, 10), shown, nil, &out)
	return out, err
}

func (c *Client) Report(ctx context.Context, shown string, in agentapi.Batch) (out agentapi.Received, err error) {
	err = c.call(ctx, otherTime, http.MethodPost, agentapi.Reports, shown, in, &out)
	return out, err
}

func (c *Client) call(ctx context.Context, limit time.Duration, method, path, shown string, in, out any) error {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	var body io.Reader = http.NoBody
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	request, err := http.NewRequestWithContext(ctx, method, c.address+path, body)
	if err != nil {
		return err
	}
	if in != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if shown != "" {
		request.Header.Set("Authorization", "Bearer "+shown)
	}
	answer, err := c.http.Do(request)
	if err != nil {
		return err
	}
	defer answer.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(answer.Body, agentapi.LargestBody))
	if err != nil {
		return err
	}
	if answer.StatusCode != http.StatusOK {
		refusal := &Refusal{}
		if json.Unmarshal(raw, refusal) != nil || refusal.Code == "" {
			refusal.Code = "unknown_answer"
		}
		refusal.Status = answer.StatusCode
		return refusal
	}
	if json.Unmarshal(raw, out) != nil {
		return errors.New("the answer of Ark cannot be read")
	}
	return nil
}
