package s3test

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"log"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/egress"
)

const (
	Address  = "https://s3." + Domain
	Second   = "https://s3-second." + Domain
	Provider = "minio"
	machine  = "93.184.215.15"
	Domain   = "example.com"
)

type Rights struct{ Writes, Deletes, DeletesVersions, NoLists bool }

var (
	Reader      = Rights{}
	Maintenance = Rights{Writes: true, Deletes: true}
)

type Key struct{ ID, Secret, Token string }

type Request struct {
	Key, Method, Host, Path string
	Query                   url.Values
}

func (r Request) String() string {
	return r.Key + " " + r.Method + " " + r.Host + r.Path + "?" + r.Query.Encode()
}

type Kind struct {
	WithoutVersions  bool
	WithoutMultipart bool
	Locks            bool
	SilentAboutLocks bool
	Expires          bool
	OtherContent     bool
	SameVersion      bool
	DeletesAnyway    bool
}

type version struct {
	id, etag string
	content  []byte
	marker   bool
}

type Server struct {
	http *httptest.Server

	mu       sync.Mutex
	kind     Kind
	keys     map[string]Rights
	versions map[string][]version
	uploads  map[string][]byte
	seen     []Request
	before   func(Request) http.HandlerFunc
}

func Start(t *testing.T) *Server {
	t.Helper()
	s := &Server{keys: map[string]Rights{}, versions: map[string][]version{}, uploads: map[string][]byte{}}
	s.http = httptest.NewUnstartedServer(http.HandlerFunc(s.serve))
	s.http.Config.ErrorLog = log.New(io.Discard, "", 0)
	s.http.StartTLS()
	t.Cleanup(s.http.Close)
	return s
}

func (s *Server) Listens() (address string, certificate []byte) {
	return s.http.Listener.Addr().String(), s.http.Certificate().Raw
}

func (s *Server) Join(network egress.Network) egress.Network {
	address, _ := s.Listens()
	network.Roots.AddCert(s.http.Certificate())
	return Joined(network, address)
}

func Joined(network egress.Network, address string) egress.Network {
	lookup, dial := network.Lookup, network.Dial
	network.Lookup = func(ctx context.Context, host string) ([]netip.Addr, error) {
		if name, below := strings.CutSuffix(host, "."+Domain); host == Domain || below && strings.HasPrefix(name, "s3") {
			return []netip.Addr{netip.MustParseAddr(machine)}, nil
		}
		return lookup(ctx, host)
	}
	network.Dial = func(ctx context.Context, to netip.AddrPort) (net.Conn, error) {
		if to.Addr().String() == machine {
			return new(net.Dialer).DialContext(ctx, "tcp", address)
		}
		return dial(ctx, to)
	}
	return network
}

func (s *Server) change(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f()
}

func (s *Server) Become(kind Kind)                           { s.change(func() { s.kind = kind }) }
func (s *Server) Before(hook func(Request) http.HandlerFunc) { s.change(func() { s.before = hook }) }
func (s *Server) Allow(key Key, rights Rights)               { s.change(func() { s.keys[key.ID] = rights }) }

func (s *Server) NewKey(name string, rights Rights) Key {
	key := Key{ID: name + "-" + uuid.NewString()[:8], Secret: "marked-secret-key-" + uuid.NewString(), Token: "marked-session-token-" + uuid.NewString()}
	s.Allow(key, rights)
	return key
}

func (s *Server) Seen() (seen []Request) {
	s.change(func() { seen = slices.Clone(s.seen) })
	return seen
}

func (s *Server) Kept(path string) (ids []string) {
	s.change(func() {
		for _, v := range s.versions[path] {
			ids = append(ids, v.id)
		}
	})
	return ids
}

func (s *Server) At(number int, act func() http.HandlerFunc) {
	asked := 0
	s.Before(func(Request) http.HandlerFunc {
		s.mu.Lock()
		asked++
		now := asked == number
		s.mu.Unlock()
		if now {
			return act()
		}
		return nil
	})
}

func (s *Server) Hold(t *testing.T, number int) (reached <-chan struct{}, release func()) {
	t.Helper()
	arrived, free := make(chan struct{}), make(chan struct{})
	release = sync.OnceFunc(func() { close(free) })
	t.Cleanup(release)
	s.At(number, func() http.HandlerFunc {
		close(arrived)
		<-free
		return nil
	})
	return arrived, release
}

func (s *Server) HoldAll(t *testing.T) (reached <-chan string, release func()) {
	t.Helper()
	arrived, free := make(chan string, 1000), make(chan struct{})
	release = sync.OnceFunc(func() { close(free) })
	t.Cleanup(release)
	s.Before(func(asked Request) http.HandlerFunc {
		arrived <- asked.Key
		<-free
		return nil
	})
	return arrived, release
}

func Fail(status int, code, message string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(status)
		_, _ = fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?><Error><Code>%s</Code><Message>%s</Message></Error>`, code, message)
	}
}

func Vanish(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }

func say(w http.ResponseWriter, document string) {
	w.Header().Set("Content-Type", "application/xml")
	_, _ = io.WriteString(w, xml.Header+document)
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		panic(http.ErrAbortHandler)
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	_, signed, _ := strings.Cut(r.Header.Get("Authorization"), "Credential=")
	id, _, _ := strings.Cut(signed, "/")
	asked := Request{Key: id, Method: r.Method, Host: r.Host, Path: r.URL.Path, Query: r.URL.Query()}
	var before func(Request) http.HandlerFunc
	s.change(func() {
		s.seen = append(s.seen, asked)
		before = s.before
	})
	if before != nil {
		if instead := before(asked); instead != nil {
			instead(w, r)
			return
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rights, known := s.keys[id]
	if !known {
		Fail(http.StatusForbidden, "InvalidAccessKeyId", "The Access Key Id you provided does not exist in our records.")(w, r)
		return
	}
	s.act(w, r, asked, rights, body)
}

func (s *Server) act(w http.ResponseWriter, r *http.Request, asked Request, rights Rights, body []byte) {
	denied := Fail(http.StatusForbidden, "AccessDenied", "Access Denied.")
	query, versionID := asked.Query, asked.Query.Get("versionId")
	switch {
	case query.Has("retention") || query.Has("legal-hold"):
		s.tellLock(w, r, query.Has("retention"), rights)
	case r.Method == http.MethodGet && query.Has("list-type") && rights.NoLists:
		denied(w, r)
	case r.Method == http.MethodGet && query.Has("list-type"):
		s.list(w, asked.Path, query)
	case r.Method == http.MethodGet:
		s.read(w, r, asked.Path, versionID)
	case r.Method == http.MethodPost && query.Has("uploads"):
		switch {
		case s.kind.WithoutMultipart:
			Fail(http.StatusNotImplemented, "NotImplemented", "A header you provided implies functionality that is not implemented.")(w, r)
		case !rights.Writes:
			denied(w, r)
		default:
			id := uuid.NewString()
			s.uploads[id] = nil
			say(w, "<InitiateMultipartUploadResult><UploadId>"+id+"</UploadId></InitiateMultipartUploadResult>")
		}
	case query.Has("uploadId"):
		s.upload(w, r, asked.Path, query.Get("uploadId"), body)
	case r.Method == http.MethodPut && rights.Writes:
		s.store(w, asked.Path, body)
	case r.Method == http.MethodDelete && versionID != "" && s.kind.DeletesAnyway:
		s.forget(asked.Path, versionID)
		denied(w, r)
	case r.Method == http.MethodDelete && versionID != "" && rights.DeletesVersions:
		if s.kind.Locks {
			Fail(http.StatusForbidden, "AccessDenied", "Access Denied because object protected by object lock.")(w, r)
			return
		}
		s.forget(asked.Path, versionID)
		w.Header().Set("X-Amz-Version-Id", versionID)
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodDelete && versionID == "" && rights.Deletes:
		marker := version{id: uuid.NewString(), marker: true}
		s.versions[asked.Path] = append(s.versions[asked.Path], marker)
		w.Header().Set("X-Amz-Delete-Marker", "true")
		w.Header().Set("X-Amz-Version-Id", marker.id)
		w.WriteHeader(http.StatusNoContent)
	default:
		denied(w, r)
	}
}

func (s *Server) list(w http.ResponseWriter, bucket string, query url.Values) {
	var found strings.Builder
	most, _ := strconv.Atoi(cmp.Or(query.Get("max-keys"), "1000"))
	listed := 0
	for _, path := range slices.Sorted(maps.Keys(s.versions)) {
		name, inside := strings.CutPrefix(path, bucket)
		if kept := s.versions[path]; inside && strings.HasPrefix(name, query.Get("prefix")) && len(kept) > 0 && !kept[len(kept)-1].marker {
			if listed++; listed > most {
				break
			}
			last := kept[len(kept)-1]
			_, _ = fmt.Fprintf(&found, "<Contents><Key>%s</Key><LastModified>2026-12-31T00:00:00.000Z</LastModified><ETag>&quot;%s&quot;</ETag><Size>%d</Size><StorageClass>STANDARD</StorageClass></Contents>",
				name, last.etag, len(last.content))
		}
	}
	say(w, fmt.Sprintf("<ListBucketResult><IsTruncated>%t</IsTruncated>%s</ListBucketResult>", listed > most, &found))
}

func (s *Server) Put(path string, content []byte) {
	s.change(func() { s.store(httptest.NewRecorder(), path, content) })
}

func (s *Server) Forget(path string) { s.change(func() { delete(s.versions, path) }) }

func (s *Server) forget(path, versionID string) {
	s.versions[path] = slices.DeleteFunc(s.versions[path], func(v version) bool { return v.id == versionID })
}

func (s *Server) tellLock(w http.ResponseWriter, r *http.Request, retention bool, rights Rights) {
	switch {
	case s.kind.SilentAboutLocks:
		Fail(http.StatusForbidden, "AccessDenied", "Access Denied.")(w, r)
	case !rights.Writes:
		Fail(http.StatusForbidden, "AccessDenied", "Access Denied.")(w, r)
	case !s.kind.Locks:
		Fail(http.StatusBadRequest, "InvalidRequest", "Bucket is missing ObjectLockConfiguration")(w, r)
	case retention:
		say(w, "<Retention><Mode>GOVERNANCE</Mode><RetainUntilDate>2099-01-01T00:00:00Z</RetainUntilDate></Retention>")
	default:
		Fail(http.StatusNotFound, "NoSuchObjectLockConfiguration", "The specified object does not have a ObjectLock configuration")(w, r)
	}
}

func (s *Server) read(w http.ResponseWriter, r *http.Request, path, versionID string) {
	for _, v := range slices.Backward(s.versions[path]) {
		if versionID == "" && !v.marker || versionID != "" && v.id == versionID {
			s.describe(w, v)
			if s.kind.OtherContent {
				_, _ = io.WriteString(w, "other content")
				return
			}
			_, _ = w.Write(v.content)
			return
		}
	}
	Fail(http.StatusNotFound, "NoSuchVersion", "The specified version does not exist.")(w, r)
}

func (s *Server) describe(w http.ResponseWriter, v version) {
	if !s.kind.WithoutVersions {
		w.Header().Set("X-Amz-Version-Id", v.id)
	}
	if s.kind.Expires {
		w.Header().Set("X-Amz-Expiration", `expiry-date="Fri, 01 Jan 2099 00:00:00 GMT", rule-id="old"`)
	}
	w.Header().Set("Etag", `"`+v.etag+`"`)
}

func (s *Server) store(w http.ResponseWriter, path string, content []byte) version {
	sum := sha256.Sum256(content)
	made := version{id: uuid.NewString(), etag: hex.EncodeToString(sum[:16]), content: content}
	if s.kind.WithoutVersions {
		s.versions[path] = nil
	}
	if s.kind.SameVersion {
		made.id = "the-only-version"
	}
	s.versions[path] = append(s.versions[path], made)
	s.describe(w, made)
	return made
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request, path, id string, body []byte) {
	content, known := s.uploads[id]
	switch {
	case !known:
		Fail(http.StatusNotFound, "NoSuchUpload", "The specified multipart upload does not exist.")(w, r)
	case r.Method == http.MethodPut:
		s.uploads[id] = body
		w.Header().Set("Etag", `"part"`)
	case r.Method == http.MethodDelete:
		delete(s.uploads, id)
		w.WriteHeader(http.StatusNoContent)
	default:
		delete(s.uploads, id)
		made := s.store(w, path, content)
		say(w, `<CompleteMultipartUploadResult><ETag>&quot;`+made.etag+`&quot;</ETag></CompleteMultipartUploadResult>`)
	}
}
