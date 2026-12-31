package s3

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
)

func TestSignaturesOfTheAWSDocumentation(t *testing.T) {
	key := Key{AccessKeyID: secret.New("AKIAIOSFODNN7EXAMPLE"), SecretAccessKey: secret.New("wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY")}
	at := time.Date(2013, time.May, 24, 0, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		method, address, body string
		headers               map[string]string
		signature             string
	}{
		"get an object": {http.MethodGet, "https://examplebucket.s3.amazonaws.com/test.txt", "", map[string]string{"Range": "bytes=0-9"},
			"f0e8bdb87c964420e857bd35b5d6ed310bd44f0170aba48dd91039c6036bdb41"},
		"the lifecycle of a bucket": {http.MethodGet, "https://examplebucket.s3.amazonaws.com/?lifecycle=", "", nil,
			"fea454ca298b7da1c68078a5d1bdbfbbe0d65c699e0f91ac7a200a0136783543"},
		"list a bucket": {http.MethodGet, "https://examplebucket.s3.amazonaws.com/?max-keys=2&prefix=J", "", nil,
			"34b48302e7b5fa45bde8084f4b7868a86f0a534bc59db6670ed5711ef69dc6f7"},
	} {
		r, err := http.NewRequestWithContext(t.Context(), c.method, c.address, http.NoBody)
		if err != nil {
			t.Fatal(err)
		}
		for name, value := range c.headers {
			r.Header.Set(name, value)
		}
		sign(r, []byte(c.body), "us-east-1", key, at)
		if got := r.Header.Get("Authorization"); !strings.HasSuffix(got, "Signature="+c.signature) || !strings.Contains(got, "Credential=AKIAIOSFODNN7EXAMPLE/20130524/us-east-1/s3/aws4_request") {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestUnderstand(t *testing.T) {
	const (
		lost     = `<Error><Code>InvalidRequest</Code><Message>Bucket is missing Object Lock Configuration</Message></Error>`
		cephLost = `<Error><Code>InvalidRequest</Code><Message>bucket object lock not configured</Message></Error>`
	)
	for name, c := range map[string]struct {
		status  int
		headers map[string]string
		body    string
		want    Answer
		done    bool
	}{
		"a version":                   {200, map[string]string{"X-Amz-Version-Id": "3/L4kqtJlcpXroDTDmJ+rmSpXd3dIbrHY"}, "", Answer{VersionID: "3/L4kqtJlcpXroDTDmJ+rmSpXd3dIbrHY"}, true},
		"no version":                  {200, map[string]string{"X-Amz-Version-Id": "null"}, "", Answer{}, true},
		"a version with a line break": {200, map[string]string{"X-Amz-Version-Id": "a\nb"}, "", Answer{}, true},
		"a very long version":         {200, map[string]string{"X-Amz-Version-Id": strings.Repeat("a", 1025)}, "", Answer{}, true},
		"an error that says done":     {200, nil, `<Error><Code>InternalError</Code></Error>`, Answer{Code: "InternalError"}, false},
		"an unknown code":             {400, nil, `<Error><Code>marked</Code><Message>marked</Message></Error>`, Answer{Code: Other}, false},
		"no document":                 {403, nil, `marked`, Answer{Code: Other}, false},
		"another request":             {400, nil, `<Error><Code>InvalidRequest</Code><Message>marked</Message></Error>`, Answer{Code: "InvalidRequest"}, false},
		"a bucket without locks":      {400, nil, lost, Answer{Code: NoBucketLock}, false},
		"a Ceph bucket without locks": {400, nil, cephLost, Answer{Code: NoBucketLock}, false},
		"an object without a lock":    {404, nil, `<Error><Code>NoSuchObjectLockConfiguration</Code></Error>`, Answer{Code: NoObjectLock}, false},
		"a hold":                      {200, nil, `<LegalHold><Status>ON</Status></LegalHold>`, Answer{Lock: Locked}, true},
		"no hold":                     {200, nil, `<LegalHold><Status>OFF</Status></LegalHold>`, Answer{Lock: Unlocked}, true},
		"a retention":                 {200, nil, `<Retention><Mode>COMPLIANCE</Mode></Retention>`, Answer{Lock: Locked}, true},
		"a retention without a mode":  {200, nil, `<Retention></Retention>`, Answer{}, true},
		"another document":            {200, nil, `<Status>OFF</Status>`, Answer{}, true},
	} {
		response := &http.Response{StatusCode: c.status, Header: http.Header{}}
		for header, value := range c.headers {
			response.Header.Set(header, value)
		}
		got := understand(response, []byte(c.body))
		if got.Status != c.status || got.Code != c.want.Code || got.VersionID != c.want.VersionID || got.Lock != c.want.Lock || got.Done() != c.done || c.status >= 300 && got.Body != nil {
			t.Errorf("%s: %+v, done %v, want %+v", name, got, got.Done(), c.want)
		}
	}
}

func TestNames(t *testing.T) {
	for body, want := range map[string]struct {
		names []string
		all   bool
	}{
		`<ListBucketResult><IsTruncated>false</IsTruncated><Contents><Key>a/keys/1</Key></Contents><Contents><Key>a/keys/2</Key></Contents></ListBucketResult>`: {[]string{"1", "2"}, true},
		`<ListBucketResult><IsTruncated>true</IsTruncated><Contents><Key>a/keys/1</Key></Contents></ListBucketResult>`:                                          {[]string{"1"}, false},
		`<ListBucketResult></ListBucketResult>`:    {nil, true},
		`<Error><Code>AccessDenied</Code></Error>`: {nil, false}, `<ListBucketResult><Contents>`: {nil, false}, `{}`: {nil, false}, ``: {nil, false},
	} {
		names, all := Answer{Body: []byte(body)}.Names("a/keys/")
		if !slices.Equal(names, want.names) || all != want.all {
			t.Errorf("%s = %q, %v", body, names, all)
		}
	}
}
