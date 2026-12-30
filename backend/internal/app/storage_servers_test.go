package app_test

import (
	"cmp"
	"crypto/md5"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"maps"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/LunarLabsLLC/Ark/backend/internal/storages"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/bucket"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/probe"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3/s3test"
)

const (
	realStorage = "https://" + s3test.Domain
	versions    = `<VersioningConfiguration xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Status>Enabled</Status></VersioningConfiguration>`
	locks       = `<ObjectLockConfiguration xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><ObjectLockEnabled>Enabled</ObjectLockEnabled><Rule><DefaultRetention><Mode>GOVERNANCE</Mode><Days>1</Days></DefaultRetention></Rule></ObjectLockConfiguration>`
	expiration  = `<LifecycleConfiguration xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Rule><ID>old</ID><Status>Enabled</Status><Filter><Prefix></Prefix></Filter><Expiration><Days>30</Days></Expiration></Rule></LifecycleConfiguration>`
)

type storageServer struct {
	kind, address string
	keys          func(t *testing.T, address, bucket string, policies bucket.Policies) (reader, maintenance s3test.Key)
}

var storageServers = []storageServer{
	{"minio", "http://127.0.0.1:59000", minioKeys},
	{"versitygw", "http://127.0.0.1:57070", versityKeys},
}

func asRoot(t *testing.T, service, method, address, body string, more ...string) []byte {
	t.Helper()
	sum := md5.Sum([]byte(body))
	given := append([]string{
		"--silent", "--show-error", "--fail-with-body", "--aws-sigv4", "aws:amz:us-east-1:" + service, "--user", "ark:ark-at-test",
		"--request", method, "--header", "Content-MD5: " + base64.StdEncoding.EncodeToString(sum[:]), "--data-binary", body, address,
	}, more...)
	said, err := exec.CommandContext(t.Context(), "curl", given...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s %s (start the servers with maid services-up): %v\n%s", method, address, err, said)
	}
	return said
}

func minioKeys(t *testing.T, address, _ string, policies bucket.Policies) (reader, maintenance s3test.Key) {
	t.Helper()
	made := func(policy string) s3test.Key {
		var answer struct {
			Of struct {
				ID     string `xml:"AccessKeyId"`
				Secret string `xml:"SecretAccessKey"`
				Token  string `xml:"SessionToken"`
			} `xml:"AssumeRoleResult>Credentials"`
		}
		order := url.Values{"Action": {"AssumeRole"}, "Version": {"2011-06-15"}, "DurationSeconds": {"3600"}, "Policy": {policy}}
		if err := xml.Unmarshal(asRoot(t, "sts", http.MethodPost, address, order.Encode()), &answer); err != nil {
			t.Fatal(err)
		}
		return s3test.Key{ID: answer.Of.ID, Secret: answer.Of.Secret, Token: answer.Of.Token}
	}
	return made(policies.Reader), made(policies.Maintenance)
}

func versityKeys(t *testing.T, address, name string, policies bucket.Policies) (reader, maintenance s3test.Key) {
	t.Helper()
	var whole struct {
		Version   string
		Statement []map[string]any
	}
	made := func(policy string) s3test.Key {
		key := s3test.Key{ID: uuid.NewString(), Secret: uuid.NewString()}
		asRoot(t, "s3", http.MethodPatch, address+"/create-user", "<Account><Access>"+key.ID+"</Access><Secret>"+key.Secret+"</Secret><Role>user</Role></Account>")
		before := whole.Statement
		whole.Statement = nil
		if err := json.Unmarshal([]byte(policy), &whole); err != nil {
			t.Fatal(err)
		}
		for _, statement := range whole.Statement {
			statement["Principal"] = map[string]string{"AWS": key.ID}
		}
		whole.Statement = append(before, whole.Statement...)
		return key
	}
	reader, maintenance = made(policies.Reader), made(policies.Maintenance)
	text, err := json.Marshal(whole)
	if err != nil {
		t.Fatal(err)
	}
	asRoot(t, "s3", http.MethodPut, address+"/"+name+"?policy=", string(text))
	return reader, maintenance
}

func TestStorageServers(t *testing.T) {
	t.Parallel()
	abilities := func(locks bool, expires *bool) probe.Abilities {
		return probe.Abilities{Versioning: new(true), Multipart: new(true), ObjectLock: &locks, Expiration: expires}
	}
	for _, server := range storageServers {
		t.Run(server.kind, func(t *testing.T) {
			t.Parallel()
			s := populate(t)
			to, err := url.Parse(server.address)
			if err != nil {
				t.Fatal(err)
			}
			forward := &httputil.ReverseProxy{Transport: &http.Transport{DisableKeepAlives: true}, Rewrite: func(r *httputil.ProxyRequest) {
				r.SetURL(to)
				r.Out.Host = r.In.Host
			}}
			s.store.Before(func(s3test.Request) http.HandlerFunc { return forward.ServeHTTP })
			provider := server.kind + "-real"
			s.operate("record-address", realStorage, provider)

			for name, c := range map[string]struct {
				bucket     map[string]string
				locks      bool
				policies   func(*bucket.Policies)
				addressing string
				problem    string
				abilities  probe.Abilities
			}{
				"a bucket with versions": {bucket: map[string]string{"versioning": versions}, abilities: abilities(false, nil)},
				"in front of the host":   {bucket: map[string]string{"versioning": versions}, addressing: "virtual_host", abilities: abilities(false, nil)},
				"a bucket for locks":     {locks: true, abilities: abilities(true, nil)},
				"locks for everything":   {bucket: map[string]string{"object-lock": locks}, locks: true, problem: "locked", abilities: probe.Abilities{Versioning: new(true), ObjectLock: new(true)}},
				"without versions":       {problem: "no_versions", abilities: probe.Abilities{Versioning: new(false)}},
				"objects that expire":    {bucket: map[string]string{"versioning": versions, "lifecycle": expiration}, abilities: abilities(false, new(true))},
				"a reader that writes": {bucket: map[string]string{"versioning": versions}, policies: func(p *bucket.Policies) { p.Reader = p.Maintenance },
					problem: "reader_can_write", abilities: abilities(false, nil)},
				"a maintenance that deletes versions": {bucket: map[string]string{"versioning": versions}, policies: func(p *bucket.Policies) {
					p.Maintenance = strings.NewReplacer(`"s3:PutObject"`, `"s3:PutObject", "s3:DeleteObjectVersion"`, `"Deny"`, `"Allow"`).Replace(p.Maintenance)
				}, problem: "can_delete_versions", abilities: abilities(false, nil)},
			} {
				if c.bucket["lifecycle"] != "" && server.kind == "versitygw" {
					continue
				}
				made := "s3-ark-" + uuid.NewString()[:13]
				var headers []string
				if c.locks {
					headers = []string{"--header", "x-amz-bucket-object-lock-enabled: true"}
				}
				asRoot(t, "s3", http.MethodPut, server.address+"/"+made, "", headers...)
				for _, setting := range slices.Sorted(maps.Keys(c.bucket)) {
					asRoot(t, "s3", http.MethodPut, server.address+"/"+made+"?"+setting+"=", c.bucket[setting])
				}
				s.operate("record-bucket", provider, made, s.home.slug)
				owner := s.person(s.home, "owner")
				where := url.Values{"provider": {provider}, "address": {realStorage}, "bucket": {made}, "prefix": {ownPrefix}}
				found := read[storages.Lookup](t, owner.must(http.MethodGet, "/api/v1/orgs/"+s.home.slug+"/bucket-check?"+where.Encode(), nil))
				if c.policies != nil {
					c.policies(&found.Policies)
				}
				reader, maintenance := server.keys(t, server.address, made, found.Policies)
				body := s.newStorage(s.home)
				maps.Copy(body, object{"provider": provider, "address": realStorage, "bucket": made, "addressing": cmp.Or(c.addressing, "path"), "reader": keyOf(reader), "maintenance": keyOf(maintenance)})
				p := place{scene: s, owner: owner, id: read[storages.Storage](t, owner.must(http.MethodPost, "/api/v1/orgs/"+s.home.slug+"/storages", body)).ID}
				p.at = "/api/v1/orgs/" + s.home.slug + "/storages/" + p.id
				got := p.test()
				if c.problem == "" {
					told(t, name, got, "tested", "passed", "")
				} else {
					told(t, name, got, "test_failed", "failed", c.problem)
				}
				if found := got.LastTest.Abilities; !reflect.DeepEqual(found, c.abilities) {
					said, err := json.Marshal(found)
					t.Errorf("%s: found %s %v", name, said, err)
				}
				var kept, told []string
				var listed struct {
					Version, DeleteMarker []struct{ Key, VersionId string }
				}
				if err := xml.Unmarshal(asRoot(t, "s3", http.MethodGet, server.address+"/"+made+"?versions=", ""), &listed); err != nil {
					t.Fatal(err)
				}
				for _, version := range append(listed.Version, listed.DeleteMarker...) {
					kept = append(kept, version.Key+" "+version.VersionId)
				}
				for _, left := range got.LastTest.Left {
					told = append(told, got.LastTest.Object+" "+*cmp.Or(left.ID, new("null")))
				}
				if slices.Sort(kept); !slices.Equal(kept, slices.Sorted(slices.Values(told))) {
					t.Errorf("%s: the storage keeps %q, and Ark says %q", name, kept, told)
				}
			}
		})
	}
}
