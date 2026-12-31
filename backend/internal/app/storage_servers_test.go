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
	"os"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/egress"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/bucket"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/probe"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3/s3test"
)

const (
	realStorage = "https://" + s3test.Domain
	versions    = `<VersioningConfiguration xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Status>Enabled</Status></VersioningConfiguration>`
	locks       = `<ObjectLockConfiguration xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><ObjectLockEnabled>Enabled</ObjectLockEnabled><Rule><DefaultRetention><Mode>GOVERNANCE</Mode><Days>1</Days></DefaultRetention></Rule></ObjectLockConfiguration>`
	expiration  = `<LifecycleConfiguration xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Rule><ID>old</ID><Status>Enabled</Status><Filter><Prefix></Prefix></Filter><Expiration><Days>30</Days></Expiration></Rule></LifecycleConfiguration>`
)

type storageServer struct {
	provider, address string
	keys              func(t *testing.T, address, bucket string, policies bucket.Policies) (reader, maintenance s3test.Key)
	skipped           map[string]string
}

var storageServers = []storageServer{
	{"minio-real", "http://ark:ark-at-test@127.0.0.1:19000", minioKeys, nil},
	{"versitygw-real", "http://ark:ark-at-test@127.0.0.1:17070", versityKeys, map[string]string{
		"objects that expire": "VersityGW 1.12.0 has no lifecycle rules and answers them with 501 NotImplemented",
	}},
	{"minio-floci", "http://test:test@127.0.0.1:14566", flociKeys, nil},
	{"ceph-real", "http://ark:ark-at-test@127.0.0.1:18000", cephKeys, nil},
}

func asRoot(t *testing.T, service, method, address, body string, more ...string) []byte {
	t.Helper()
	sum := md5.Sum([]byte(body))
	given := append([]string{
		"--silent", "--show-error", "--fail-with-body", "--aws-sigv4", "aws:amz:us-east-1:" + service,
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
	return bucketPolicyKeys(t, address, name, policies, func(key s3test.Key) string {
		asRoot(t, "s3", http.MethodPatch, address+"/create-user", "<Account><Access>"+key.ID+"</Access><Secret>"+key.Secret+"</Secret><Role>user</Role></Account>")
		return key.ID
	})
}

func cephKeys(t *testing.T, address, name string, policies bucket.Policies) (reader, maintenance s3test.Key) {
	t.Helper()
	return bucketPolicyKeys(t, address, name, policies, func(key s3test.Key) string {
		user := url.Values{"uid": {key.ID}, "display-name": {key.ID}, "access-key": {key.ID}, "secret-key": {key.Secret}}
		asRoot(t, "s3", http.MethodPut, address+"/admin/user?"+user.Encode(), "")
		return "arn:aws:iam:::user/" + key.ID
	})
}

func bucketPolicyKeys(t *testing.T, address, name string, policies bucket.Policies, principal func(s3test.Key) string) (reader, maintenance s3test.Key) {
	t.Helper()
	var whole struct {
		Version   string
		Statement []map[string]any
	}
	made := func(policy string) s3test.Key {
		key := s3test.Key{ID: uuid.NewString(), Secret: uuid.NewString()}
		who := principal(key)
		before := whole.Statement
		whole.Statement = nil
		if err := json.Unmarshal([]byte(policy), &whole); err != nil {
			t.Fatal(err)
		}
		for _, statement := range whole.Statement {
			statement["Principal"] = map[string]string{"AWS": who}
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

func flociKeys(t *testing.T, address, _ string, policies bucket.Policies) (reader, maintenance s3test.Key) {
	t.Helper()
	made := func(policy string) s3test.Key {
		user := uuid.NewString()
		ask := func(order url.Values) []byte {
			order.Set("Version", "2010-05-08")
			order.Set("UserName", user)
			return asRoot(t, "iam", http.MethodPost, address, order.Encode())
		}
		ask(url.Values{"Action": {"CreateUser"}})
		ask(url.Values{"Action": {"PutUserPolicy"}, "PolicyName": {"ark"}, "PolicyDocument": {policy}})
		var answer struct {
			ID     string `xml:"CreateAccessKeyResult>AccessKey>AccessKeyId"`
			Secret string `xml:"CreateAccessKeyResult>AccessKey>SecretAccessKey"`
		}
		if err := xml.Unmarshal(ask(url.Values{"Action": {"CreateAccessKey"}}), &answer); err != nil {
			t.Fatal(err)
		}
		return s3test.Key{ID: answer.ID, Secret: answer.Secret}
	}
	return made(policies.Reader), made(policies.Maintenance)
}

func versionsIn(t *testing.T, listing []byte) (kept []string) {
	t.Helper()
	var listed struct {
		Version, DeleteMarker []struct{ Key, VersionId string }
	}
	if err := xml.Unmarshal(listing, &listed); err != nil {
		t.Fatal(err)
	}
	for _, version := range append(listed.Version, listed.DeleteMarker...) {
		kept = append(kept, version.Key+" "+version.VersionId)
	}
	slices.Sort(kept)
	return kept
}

func namesWhatIsLeft(t *testing.T, name string, got storages.Storage, listing []byte) {
	t.Helper()
	var told []string
	for _, left := range got.LastTest.Left {
		told = append(told, got.LastTest.Object+" "+*cmp.Or(left.ID, new("null")))
	}
	slices.Sort(told)
	if kept := versionsIn(t, listing); !slices.Equal(kept, told) {
		t.Errorf("%s: the storage keeps %q, and Ark says %q", name, kept, told)
	}
}

func finds(t *testing.T, name string, got storages.Storage, want probe.Abilities) {
	t.Helper()
	if found := got.LastTest.Abilities; !reflect.DeepEqual(found, want) {
		said, err := json.Marshal(found)
		t.Errorf("%s: found %s %v", name, said, err)
	}
}

func abilities(locks bool, expires *bool) probe.Abilities {
	return probe.Abilities{Versioning: new(true), Multipart: new(true), ObjectLock: &locks, Expiration: expires}
}

func TestStorageServers(t *testing.T) {
	t.Parallel()
	for _, server := range storageServers {
		t.Run(server.provider, func(t *testing.T) {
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
			s.operate("record-address", realStorage, server.provider)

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
				if reason := server.skipped[name]; reason != "" {
					t.Run(name, func(t *testing.T) { t.Skip(reason) })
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
				s.operate("record-bucket", server.provider, made, s.home.slug)
				owner := s.person(s.home, "owner")
				where := url.Values{"provider": {server.provider}, "address": {realStorage}, "bucket": {made}, "prefix": {ownPrefix}}
				found := read[storages.Lookup](t, owner.must(http.MethodGet, "/api/v1/orgs/"+s.home.slug+"/bucket-check?"+where.Encode(), nil))
				if c.policies != nil {
					c.policies(&found.Policies)
				}
				reader, maintenance := server.keys(t, server.address, made, found.Policies)
				body := s.newStorage(s.home)
				maps.Copy(body, object{"provider": server.provider, "address": realStorage, "bucket": made, "addressing": cmp.Or(c.addressing, "path"), "reader": keyOf(reader), "maintenance": keyOf(maintenance)})
				p := place{scene: s, owner: owner, id: read[storages.Storage](t, owner.must(http.MethodPost, "/api/v1/orgs/"+s.home.slug+"/storages", body)).ID}
				p.at = "/api/v1/orgs/" + s.home.slug + "/storages/" + p.id
				got := p.test()
				if c.problem == "" {
					told(t, name, got, "tested", "passed", "")
				} else {
					told(t, name, got, "test_failed", "failed", c.problem)
				}
				finds(t, name, got, c.abilities)
				namesWhatIsLeft(t, name, got, asRoot(t, "s3", http.MethodGet, server.address+"/"+made+"?versions=", ""))
			}
		})
	}
}

func TestIDrive(t *testing.T) {
	t.Parallel()
	given := map[string]string{"ENDPOINT": "", "REGION": "", "BUCKET": "", "ACCESS_KEY_ID": "", "SECRET_ACCESS_KEY": ""}
	for name := range given {
		if given[name] = os.Getenv("ARK_IDRIVE_" + name); given[name] == "" {
			t.Skip("ARK_IDRIVE_" + name + " is not set")
		}
	}
	const provider = "minio-idrive"
	key, prefix := s3test.Key{ID: given["ACCESS_KEY_ID"], Secret: given["SECRET_ACCESS_KEY"]}, ownPrefix+uuid.NewString()+"/"
	client := s3.New(egress.NewClient(egress.Internet(), egress.Rules{}))
	ask := func(method, object string, query url.Values) []byte {
		t.Helper()
		answer, err := client.Send(t.Context(), s3.Place{Address: given["ENDPOINT"], Bucket: given["BUCKET"], Region: given["REGION"], Addressing: s3.PathStyle},
			s3.Key{AccessKeyID: secret.New(key.ID), SecretAccessKey: secret.New(key.Secret)}, s3.Request{Method: method, Object: object, Query: query})
		if err != nil || !answer.Done() {
			t.Fatalf("%s %s = %d %s %v", method, object, answer.Status, answer.Code, err)
		}
		return answer.Body
	}
	own := url.Values{"versions": {""}, "prefix": {prefix}}
	defer func() {
		for _, version := range versionsIn(t, ask(http.MethodGet, "", own)) {
			object, id, _ := strings.Cut(version, " ")
			ask(http.MethodDelete, object, url.Values{"versionId": {id}})
		}
		if kept := versionsIn(t, ask(http.MethodGet, "", url.Values{"versions": {""}})); len(kept) > 0 {
			t.Errorf("the bucket is not empty: %q", kept)
		}
	}()

	db := migrated(t)
	s := populated(t, launch(t, db, configure(t, db.application.String()), egress.Internet()), online(t))
	s.operate("record-address", given["ENDPOINT"], provider)
	s.operate("record-bucket", provider, given["BUCKET"], s.home.slug)
	where := object{"provider": provider, "address": given["ENDPOINT"], "bucket": given["BUCKET"], "prefix": prefix}
	if found := s.check(s.home, where); !found.Usable || found.UsedBy != nil {
		t.Errorf("the check says usable %v, used by %v", found.Usable, found.UsedBy)
	}
	maps.Copy(where, object{"region": given["REGION"], "maintenance": keyOf(key)})
	oneKey := maps.Clone(where)
	oneKey["reader"] = keyOf(key)
	refused(t, "one key for everything", s.saves(s.home, oneKey), http.StatusUnprocessableEntity, "validation_failed")

	p := place{scene: s, owner: s.person(s.home, "owner"), id: read[storages.Storage](t, s.saves(s.home, where)).ID}
	p.at = "/api/v1/orgs/" + s.home.slug + "/storages/" + p.id
	p.owner.must(http.MethodPost, p.at+"/credentials", object{"identity": "reader", "key": keyOf(key), "bypass_denied": true})
	got := p.test()
	told(t, "with the key of maintenance for the reader", got, "test_failed", "failed", "reader_can_write")
	finds(t, "IDrive", got, abilities(false, nil))
	namesWhatIsLeft(t, "IDrive", got, ask(http.MethodGet, "", own))
}
