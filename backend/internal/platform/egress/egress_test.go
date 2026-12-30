package egress_test

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/LunarLabsLLC/Ark/backend/internal/identity/openid"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/openid/openidtest"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/egress"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3"
)

const (
	public  = "93.184.215.14"
	site    = "https://storage.example.com"
	machine = "93.184.215.77"
	anyName = "*"
)

var (
	never = []string{
		"0.0.0.0", "0.1.2.3", "127.0.0.1", "127.1.2.3", "127.255.255.255", "169.254.0.1", "169.254.169.254", "169.254.170.2",
		"100.100.100.200", "168.63.129.16", "192.0.0.1", "192.0.0.192", "192.0.2.1", "192.88.99.1", "198.18.0.1", "198.19.255.255",
		"198.51.100.1", "203.0.113.1", "224.0.0.1", "239.255.255.255", "240.0.0.1", "255.255.255.255",
		"::", "::1", "::127.0.0.1", "::7f00:1", "64:ff9b::127.0.0.1", "64:ff9b::a9fe:a9fe", "64:ff9b:1::1", "100::1",
		"2001::1", "2001:0:7f00:1::", "2001:db8::1", "2002:7f00:1::", "2002:a9fe:a9fe::1", "3fff::1", "4000::1", "5f00::1",
		"fd00:ec2::254", "fd20:ce::254", "fe80::1", "febf::1", "fec0::1", "ff02::1", "ff0e::1",
	}
	private = []string{
		"10.0.0.1", "10.255.255.255", "172.16.0.1", "172.31.255.255", "192.168.0.1", "192.168.255.255", "100.64.0.1", "100.127.255.255",
		"fc00::1", "fd12:3456:789a::1",
	}
	outside = []string{
		public, "9.255.255.255", "11.0.0.1", "100.63.255.255", "100.128.0.1", "172.15.255.255", "172.32.0.1", "192.167.255.255", "192.169.0.1",
		"198.17.255.255", "198.20.0.1", "223.255.255.255", "2606:4700::1111", "2a00:1450:4001::200e", "2001:4860:4860::8888",
	}
)

func TestA8(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]func(*testing.T, reader){
		"egress-address-notations":              addressNotations,
		"egress-name-moves":                     nameMoves,
		"egress-allowed-name-forbidden-address": allowedNameForbiddenAddress,
		"egress-redirect":                       redirect,
		"egress-endless-answer":                 endlessAnswer,
		"egress-plain-http":                     plainHTTP,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			test(t, read)
			t.Run("storage", func(t *testing.T) { test(t, readStorage) })
		})
	}
}

type reader = func(t *testing.T, client *http.Client, address string) (string, error)

func readStorage(t *testing.T, client *http.Client, address string) (string, error) {
	t.Helper()
	at, err := url.Parse(address)
	if err != nil {
		t.Fatalf("%s: %v", address, err)
	}
	bucket := strings.Trim(at.Path, "/")
	at.Path = ""
	place := s3.Place{Address: at.String(), Bucket: bucket, Region: "us-east-1", Addressing: s3.PathStyle}
	answer, err := s3.New(client).Send(t.Context(), place, s3.Key{}, s3.Request{Method: http.MethodGet, Object: "object"})
	return string(answer.Body), err
}

type world struct {
	egress.Network

	mu      sync.Mutex
	names   map[string][][]string
	lookups int
	dialed  []string
}

func watch(network egress.Network) *world {
	w := &world{names: map[string][][]string{}}
	w.Network = egress.Network{
		Lookup: func(_ context.Context, host string) ([]netip.Addr, error) {
			w.mu.Lock()
			defer w.mu.Unlock()
			w.lookups++
			answers := w.names[host]
			if len(answers) == 0 {
				answers = w.names[anyName]
			}
			if len(answers) == 0 {
				return nil, errors.New("no such host")
			}
			if len(answers) > 1 {
				w.names[host] = answers[1:]
			}
			var out []netip.Addr
			for _, text := range answers[0] {
				out = append(out, netip.MustParseAddr(text))
			}
			return out, nil
		},
		Dial: func(ctx context.Context, to netip.AddrPort) (net.Conn, error) {
			w.mu.Lock()
			w.dialed = append(w.dialed, to.String())
			w.mu.Unlock()
			return network.Dial(ctx, to)
		},
		Own: func() ([]net.Addr, error) {
			var own []net.Addr
			for _, text := range []string{"127.0.0.1/8", machine + "/24", "10.9.0.4/16", "2606:4700::77/64"} {
				ip, block, err := net.ParseCIDR(text)
				if err != nil {
					return nil, err
				}
				own = append(own, &net.IPNet{IP: ip, Mask: block.Mask})
			}
			return own, nil
		},
		Roots: network.Roots,
	}
	return w
}

func (w *world) leads(name string, answers ...[]string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.names[name] = answers
}

func (w *world) connections() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	found := w.dialed
	w.dialed = nil
	return found
}

func answers(t *testing.T, handler http.HandlerFunc) *world {
	t.Helper()
	server := httptest.NewUnstartedServer(handler)
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.StartTLS()
	t.Cleanup(server.Close)
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	return watch(egress.Network{
		Dial: func(ctx context.Context, _ netip.AddrPort) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, "tcp", server.Listener.Addr().String())
		},
		Roots: roots,
	})
}

func unreachable() *world {
	return watch(egress.Network{
		Dial: func(context.Context, netip.AddrPort) (net.Conn, error) { return nil, errors.New("nobody answers") },
	})
}

func read(t *testing.T, client *http.Client, address string) (string, error) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
	if err != nil {
		t.Fatalf("%s: %v", address, err)
	}
	response, err := client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	return string(body), err
}

func addressNotations(t *testing.T, read reader) {
	asked := func(address string, listed bool, leads ...string) []string {
		w := unreachable()
		at, err := url.Parse(address)
		if err != nil {
			t.Fatal(err)
		}
		if leads != nil {
			w.leads(at.Hostname(), leads)
		}
		var rules egress.Rules
		if listed {
			rules.Private = []string{strings.ToLower(net.JoinHostPort(at.Hostname(), "443"))}
		}
		if _, err := read(t, egress.NewClient(w.Network, rules), address); err == nil {
			t.Errorf("%s answered", address)
		}
		return w.connections()
	}
	refused := func(address string, listed bool, leads ...string) {
		t.Helper()
		if found := asked(address, listed, leads...); found != nil {
			t.Errorf("%s leading to %v, listed %t: connected to %v", address, leads, listed, found)
		}
	}
	reached := func(want, address string, listed bool, leads ...string) {
		t.Helper()
		if found := asked(address, listed, leads...); !slices.Equal(found, []string{netip.AddrPortFrom(netip.MustParseAddr(want), 443).String()}) {
			t.Errorf("%s leading to %v, listed %t: connected to %v, want %s", address, leads, listed, found, want)
		}
	}
	notations := func(text string) []string {
		ip := netip.MustParseAddr(text)
		mapped := netip.AddrFrom16(ip.As16())
		out := []string{"https://[" + mapped.StringExpanded() + "]/", "https://[" + strings.ToUpper(mapped.StringExpanded()) + "]/"}
		if ip.Is4() {
			raw := ip.As4()
			hexadecimal := netip.AddrFrom16([16]byte{10: 0xff, 11: 0xff, 12: raw[0], 13: raw[1], 14: raw[2], 15: raw[3]})
			return append(out, "https://"+text+"/", "https://["+hexadecimal.String()+"]/")
		}
		return append(out, "https://["+text+"]/")
	}
	mapped := func(text string) string { return netip.AddrFrom16(netip.MustParseAddr(text).As16()).String() }

	for _, ip := range never {
		for _, listed := range []bool{false, true} {
			for _, address := range notations(ip) {
				refused(address, listed)
			}
			refused(site, listed, ip)
			refused(site, listed, mapped(ip))
			refused(site, listed, public, ip)
			refused(site, listed, ip, public)
		}
	}
	for _, ip := range private {
		for _, address := range notations(ip) {
			refused(address, false)
			reached(ip, address, true)
		}
		refused(site, false, ip)
		refused(site, false, mapped(ip))
		refused(site, false, public, ip)
		reached(ip, site, true, ip)
		reached(ip, site, true, mapped(ip))
	}
	for _, ip := range outside {
		for _, address := range notations(ip) {
			reached(ip, address, false)
		}
		reached(ip, site, false, ip)
	}
	for _, zoned := range []string{"fe80::1%25eth0", "::1%25lo", "2606:4700::1111%25eth0", "fd12:3456:789a::1%25eth0"} {
		refused("https://["+zoned+"]/", false)
		refused("https://["+zoned+"]/", true)
	}
	for host, ip := range map[string]string{
		"2130706433": "127.0.0.1", "0x7f000001": "127.0.0.1", "0x7f.0x0.0x0.0x1": "127.0.0.1", "017700000001": "127.0.0.1", "0177.0.0.1": "127.0.0.1",
		"127.1": "127.0.0.1", "127.0.1": "127.0.0.1", "0": "0.0.0.0", "127.0.0.1.": "127.0.0.1", "127.0.0.01": "127.0.0.1", "2852039166": "169.254.169.254",
		"0xa9.0xfe.0xa9.0xfe": "169.254.169.254", "0251.0376.0251.0376": "169.254.169.254", "localhost": "127.0.0.1", "LOCALHOST": "::1", "localhost.": "127.0.0.1",
	} {
		for _, listed := range []bool{false, true} {
			if lookups, found := spelled(t, host, listed, ip); lookups != 1 || found != nil {
				t.Errorf("%s leading to %s, listed %t: connected to %v after %d lookups", host, ip, listed, found, lookups)
			}
			if lookups, found := spelled(t, host, listed, public); lookups != 1 || !slices.Equal(found, []string{public + ":443"}) {
				t.Errorf("%s leading to %s, listed %t: connected to %v after %d lookups", host, public, listed, found, lookups)
			}
		}
	}
	for _, host := range []string{"１２７.０.０.１", "127。0。0。1", "①②⑦.⓪.⓪.①", "[::ffff:127.0.0.1]", "[::ffff:7f00:1]", "[0:0:0:0:0:FFFF:7F00:0001]"} {
		if lookups, found := spelled(t, host, true, public); lookups != 0 || found != nil {
			t.Errorf("%s is an address, but connected to %v after %d lookups", host, found, lookups)
		}
	}
	refused(site+":0/", true, public)
	refused(site, false)
}

func spelled(t *testing.T, host string, listed bool, leads string) (lookups int, found []string) {
	t.Helper()
	w := unreachable()
	w.leads(anyName, []string{leads})
	var rules egress.Rules
	if listed {
		rules.Private = []string{strings.ToLower(strings.Trim(host, "[]")) + ":443", "127.0.0.1:443", "[::1]:443"}
	}
	if _, err := read(t, egress.NewClient(w.Network, rules), "https://"+host+"/"); err == nil {
		t.Errorf("%s answered", host)
	}
	return w.lookups, w.connections()
}

func nameMoves(t *testing.T, read reader) {
	for _, moved := range []string{"127.0.0.1", "169.254.169.254", "::1", "10.0.0.1", machine} {
		w := answers(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "hello") })
		w.leads("storage.example.com", []string{public}, []string{moved})
		client := egress.NewClient(w.Network, egress.Rules{})
		if body, err := read(t, client, site); body != "hello" || err != nil {
			t.Fatalf("the first connection: %q %v", body, err)
		}
		if found := w.connections(); !slices.Equal(found, []string{public + ":443"}) || w.lookups != 1 {
			t.Errorf("the first connection went to %v after %d lookups", found, w.lookups)
		}
		if body, err := read(t, client, site); err == nil {
			t.Errorf("the name moved to %s and answered %q", moved, body)
		}
		if found := w.connections(); found != nil || w.lookups != 2 {
			t.Errorf("the name moved to %s: connected to %v after %d lookups", moved, found, w.lookups)
		}
	}
}

func allowedNameForbiddenAddress(t *testing.T, read reader) {
	const database, internal = "10.0.0.5", "10.0.0.6"
	rules := egress.Rules{
		Private: []string{
			"storage.example.com:443", "storage.example.com:5432", "storage.example.com:9000", "10.0.0.5:5432", "10.9.0.4:443", "127.0.0.1:443", "169.254.169.254:443",
			"[fd00:ec2::254]:443",
		},
		Internal: func() []string {
			return []string{"database.example.com:5432", internal + ":9000", "[::]:8080", ":8080", ":9090"}
		},
	}
	w := answers(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "hello") })
	w.leads("database.example.com", []string{database})
	client := egress.NewClient(w.Network, rules)
	for _, c := range []struct {
		address, leads string
		reached        bool
	}{
		{site, "10.0.0.7", true},
		{site, database, true},
		{"https://STORAGE.example.com", "10.0.0.7", true},
		{site + ":9000", database, true},
		{site + ":5432", "10.0.0.7", true},
		{site, public, true},
		{site + ":5432", database, false},
		{site + ":5432", "::ffff:" + database, false},
		{"https://10.0.0.5:5432", "", false},
		{site + ":9000", internal, false},
		{site + ":8443", "10.0.0.7", false},
		{"https://other.example.com", "10.0.0.7", false},
		{site, "127.0.0.1", false},
		{site, "::1", false},
		{site, "169.254.169.254", false},
		{site, "fd00:ec2::254", false},
		{site, "10.9.0.4", false},
		{site, machine, false},
		{site, "2606:4700::77", false},
		{"https://10.9.0.4", "", false},
		{"https://127.0.0.1", "", false},
		{"https://169.254.169.254", "", false},
		{"https://[fd00:ec2::254]", "", false},
	} {
		at, err := url.Parse(c.address)
		if err != nil {
			t.Fatal(err)
		}
		if c.leads != "" {
			w.leads(at.Hostname(), []string{c.leads})
			w.leads(strings.ToLower(at.Hostname()), []string{c.leads})
		}
		body, err := read(t, client, c.address)
		if found := w.connections(); (found != nil) != c.reached || (body == "hello" && err == nil) != c.reached {
			t.Errorf("%s leading to %s: %q %v, connected to %v", c.address, c.leads, body, err, found)
		}
	}
	w.leads("database.example.com")
	w.leads("storage.example.com", []string{public})
	if _, err := read(t, client, site); err == nil || w.connections() != nil {
		t.Error("Ark connected although it does not know the address of its own database")
	}
	for _, known := range []bool{true, false} {
		lost, asked := answers(t, func(http.ResponseWriter, *http.Request) {}), 0
		own := lost.Own
		lost.Own = func() ([]net.Addr, error) {
			if asked++; known {
				return own()
			}
			return nil, errors.New("no answer")
		}
		lost.leads("storage.example.com", []string{public})
		lost.leads("database.example.com", []string{database})
		if _, err := read(t, egress.NewClient(lost.Network, rules), site); (err == nil) != known || (lost.connections() != nil) != known || asked != 1 {
			t.Errorf("Ark knows its own addresses: %v, asked for them %d times: %v", known, asked, err)
		}
	}

	for _, field := range []string{"token_endpoint", "jwks_uri"} {
		for _, inside := range []string{
			"https://inside.example.com:5432/x", "https://127.0.0.1/x", "https://169.254.169.254/x", "https://[::1]/x", "https://10.0.0.7/x",
			"https://10.0.0.5:5432/x",
		} {
			idp := openidtest.Start(t)
			idp.Describe(field, inside)
			w := watch(idp.Network())
			w.leads("provider.example.com", []string{public})
			w.leads("inside.example.com", []string{"127.0.0.1"})
			w.leads("database.example.com", []string{database})
			client := openid.New(egress.NewClient(w.Network, rules))
			provider := openid.Provider{Issuer: idp.Issuer, ClientID: openidtest.ClientID, ClientSecret: secret.New(openidtest.ClientSecret), RedirectURL: "https://ark.test/back"}
			proof := openid.ProofFor("browser")
			address, err := client.AuthorizationURL(t.Context(), provider, proof)
			if err != nil {
				t.Fatal(err)
			}
			if identity, err := client.Finish(t.Context(), provider, proof, idp.Authorize(t, address).Query()); err == nil {
				t.Errorf("%s at %s: signed in as %+v", field, inside, identity)
			}
			if err := client.Test(t.Context(), provider); err == nil {
				t.Errorf("%s at %s: the provider passed its test", field, inside)
			}
			for _, found := range w.connections() {
				if found != public+":443" {
					t.Errorf("%s at %s: connected to %s", field, inside, found)
				}
			}
		}
	}
}

func redirect(t *testing.T, read reader) {
	for _, status := range []int{http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		for _, target := range []string{"https://other.example.com/", "/again", "http://127.0.0.1/", "https://169.254.169.254/"} {
			requests := 0
			w := answers(t, func(w http.ResponseWriter, _ *http.Request) {
				requests++
				w.Header().Set("Location", target)
				w.WriteHeader(status)
			})
			w.leads("storage.example.com", []string{public})
			w.leads("other.example.com", []string{public})
			client := egress.NewClient(w.Network, egress.Rules{})
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				requests = 0
				request, err := http.NewRequestWithContext(t.Context(), method, site, strings.NewReader("secret"))
				if err != nil {
					t.Fatal(err)
				}
				response, err := client.Do(request)
				if err != nil {
					t.Fatal(err)
				}
				_ = response.Body.Close()
				if found := w.connections(); response.StatusCode != status || requests != 1 || len(found) != 1 {
					t.Errorf("%s with %d to %s: answer %d after %d requests to %v", method, status, target, response.StatusCode, requests, found)
				}
			}
		}
	}
	w := answers(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "https://other.example.com/")
		w.WriteHeader(http.StatusTemporaryRedirect)
	})
	w.leads(anyName, []string{public})
	if body, err := read(t, egress.NewClient(w.Network, egress.Rules{}), site); body != "" || err != nil || len(w.connections()) != 1 {
		t.Errorf("a redirect: %q %v", body, err)
	}
	idp, reached := openidtest.Start(t), openidtest.Start(t)
	idp.RedirectEverything(reached.Issuer)
	client := openid.New(egress.NewClient(idp.Network(), egress.Rules{}))
	if address, err := client.AuthorizationURL(t.Context(), openid.Provider{Issuer: idp.Issuer}, openid.ProofFor("browser")); err == nil {
		t.Errorf("discovery followed a redirect: %s", address)
	}
}

func endlessAnswer(t *testing.T, read reader) {
	const limit = 1 << 20
	chunk := bytes.Repeat([]byte("x"), 32<<10)
	w := answers(t, func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimSuffix(r.URL.Path, "/object") {
		case "/body":
			for {
				if _, err := w.Write(chunk); err != nil {
					return
				}
			}
		case "/headers":
			connection, _, err := http.NewResponseController(w).Hijack()
			if err != nil {
				return
			}
			defer connection.Close()
			_, err = io.WriteString(connection, "HTTP/1.1 200 OK\r\n")
			for err == nil {
				_, err = io.WriteString(connection, "X-More: "+string(chunk[:1<<10])+"\r\n")
			}
		case "/fits":
			_, _ = w.Write(bytes.Repeat([]byte("x"), limit))
		case "/compressed":
			if r.Header.Get("Accept-Encoding") != "" {
				w.WriteHeader(http.StatusTeapot)
			}
		}
	})
	w.leads("storage.example.com", []string{public})
	client := egress.NewClient(w.Network, egress.Rules{})
	if body, err := read(t, client, site+"/fits"); len(body) != limit || err != nil {
		t.Errorf("a body at the limit: %d bytes, %v", len(body), err)
	}
	body, err := read(t, client, site+"/body")
	if _, limited := errors.AsType[*http.MaxBytesError](err); !limited || len(body) > limit {
		t.Errorf("an endless body: %d bytes, %v", len(body), err)
	}
	if _, err := read(t, client, site+"/headers"); err == nil || !strings.Contains(errors.Unwrap(err).Error(), "headers exceeded") {
		t.Errorf("endless headers: %v", err)
	}

	synctest.Test(t, func(t *testing.T) {
		silent := watch(egress.Network{Dial: func(context.Context, netip.AddrPort) (net.Conn, error) {
			ours, theirs := net.Pipe()
			t.Cleanup(func() { _ = theirs.Close() })
			go func() { _, _ = io.Copy(io.Discard, theirs) }()
			return ours, nil
		}})
		silent.leads("storage.example.com", []string{public})
		client := egress.NewClient(silent.Network, egress.Rules{})
		begun := time.Now()
		if _, err := read(t, client, site); err == nil || time.Since(begun) > 10*time.Second {
			t.Errorf("a server that never says hello: %v after %s", err, time.Since(begun))
		}
		if client.Timeout <= 0 || client.Timeout > 30*time.Second {
			t.Errorf("the limit for one exchange is %s", client.Timeout)
		}
	})
}

func plainHTTP(t *testing.T, read reader) {
	w := answers(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "hello") })
	w.leads("storage.example.com", []string{public})
	w.leads("other.example.org", []string{public})
	client := egress.NewClient(w.Network, egress.Rules{Private: []string{"storage.example.com:80", "storage.example.com:443"}})
	for _, address := range []string{
		"http://storage.example.com", "HTTP://storage.example.com", "http://storage.example.com:443", "ftp://storage.example.com", "ws://storage.example.com",
		"file:///etc/passwd", "https://", "https://:443", "https://person@storage.example.com", "https://person:secret@storage.example.com", "//storage.example.com",
	} {
		if body, err := read(t, client, address); err == nil {
			t.Errorf("%s answered %q", address, body)
		}
		if openid.ValidIssuer(address) {
			t.Errorf("%s is a valid sign-in provider", address)
		}
	}
	if found := w.connections(); found != nil {
		t.Errorf("connected to %v", found)
	}
	if body, err := read(t, client, "HTTPS://storage.example.com"); body != "hello" || err != nil {
		t.Errorf("a correct address: %q %v", body, err)
	}
	if body, err := read(t, client, "https://other.example.org"); err == nil {
		t.Errorf("a certificate of another name was accepted: %q", body)
	}
	stranger := answers(t, func(http.ResponseWriter, *http.Request) {})
	stranger.leads("storage.example.com", []string{public})
	stranger.Roots = nil
	if _, err := read(t, egress.NewClient(stranger.Network, egress.Rules{}), site); err == nil {
		t.Error("a certificate that nobody vouches for was accepted")
	}
	for _, field := range []string{"authorization_endpoint", "token_endpoint", "jwks_uri"} {
		idp := openidtest.Start(t)
		idp.Describe(field, "http://provider.example.com/x")
		client := openid.New(egress.NewClient(idp.Network(), egress.Rules{}))
		if address, err := client.AuthorizationURL(t.Context(), openid.Provider{Issuer: idp.Issuer}, openid.ProofFor("browser")); err == nil {
			t.Errorf("a provider with %s over plain HTTP: %s", field, address)
		}
	}
}
