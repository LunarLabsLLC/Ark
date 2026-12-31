package s3

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/xml"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
)

const (
	PathStyle   = "path"
	VirtualHost = "virtual_host"
)

type Key struct {
	AccessKeyID     secret.Secret
	SecretAccessKey secret.Secret
	SessionToken    secret.Secret
}

type Place struct {
	Address    string
	Bucket     string
	Region     string
	Addressing string
}

func (p Place) of(object string) (*url.URL, error) {
	at, err := url.Parse(p.Address)
	if err != nil {
		return nil, fault.New("the address of the storage is not usable")
	}
	if p.Addressing == VirtualHost {
		at.Host = p.Bucket + "." + at.Host
		at.Path = "/" + object
	} else {
		at.Path = "/" + p.Bucket + "/" + object
	}
	return at, nil
}

type Request struct {
	Method string
	Object string
	Query  url.Values
	Body   []byte
}

type Answer struct {
	Status       int
	Code         string
	VersionID    string
	DeleteMarker bool
	Expires      bool
	ETag         string
	UploadID     string
	Lock         string
	Body         []byte
}

const (
	AccessDenied = "AccessDenied"
	NoObjectLock = "NoSuchObjectLockConfiguration"
	NoLockFound  = "ObjectLockConfigurationNotFoundError"
	NoBucketLock = "BucketWithoutObjectLock"
	Other        = "other"

	Unlocked = "none"
	Locked   = "held"

	unversioned       = "null"
	longestIdentifier = 1024
	namesInAnAnswer   = "1000"
)

var missingBucketLock = []string{"bucket is missing object", "bucket object lock not configured"}

var codes = []string{
	AccessDenied, NoObjectLock, NoLockFound, "AuthorizationHeaderMalformed", "ExpiredToken", "InternalError", "InvalidAccessKeyId", "InvalidArgument", "InvalidRequest",
	"InvalidToken", "MethodNotAllowed", "NoSuchBucket", "NoSuchKey", "NoSuchUpload", "NoSuchVersion", "NotImplemented",
	"PermanentRedirect", "RequestTimeTooSkewed", "RequestTimeout", "ServiceUnavailable", "SignatureDoesNotMatch", "SlowDown", "TemporaryRedirect", "TokenRefreshRequired",
}

func (a Answer) Done() bool { return a.Status >= 200 && a.Status < 300 && a.Code == "" }

func (a Answer) Refused() bool { return a.Status >= 400 && a.Status < 500 }

func (a Answer) Denied() bool { return a.Status == http.StatusForbidden && a.Code == AccessDenied }

type Client struct {
	http *http.Client
	now  func() time.Time
}

func New(client *http.Client) *Client { return &Client{http: client, now: time.Now} }

func (c *Client) Send(ctx context.Context, place Place, key Key, sent Request) (Answer, error) {
	at, err := place.of(sent.Object)
	if err != nil {
		return Answer{}, err
	}
	at.RawQuery = sent.Query.Encode()
	r, err := http.NewRequestWithContext(ctx, sent.Method, at.String(), bytes.NewReader(sent.Body))
	if err != nil {
		return Answer{}, fault.New("the address of the storage is not usable")
	}
	if sent.Method == http.MethodPut && !sent.Query.Has("partNumber") {
		sum := sha256.Sum256(sent.Body)
		r.Header.Set("X-Amz-Checksum-Sha256", base64.StdEncoding.EncodeToString(sum[:]))
	}
	sign(r, sent.Body, place.Region, key, c.now())
	response, err := c.http.Do(r)
	if err != nil {
		return Answer{}, fault.Wrap("ask the storage", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return Answer{}, fault.Wrap("read the answer of the storage", err)
	}
	return understand(response, body), nil
}

type document struct {
	XMLName  xml.Name
	Code     string `xml:"Code"`
	Message  string `xml:"Message"`
	UploadID string `xml:"UploadId"`
	Status   string `xml:"Status"`
	Mode     string `xml:"Mode"`
}

func understand(response *http.Response, body []byte) Answer {
	answer := Answer{
		Status: response.StatusCode, VersionID: identifier(response.Header.Get("X-Amz-Version-Id")), ETag: identifier(strings.Trim(response.Header.Get("Etag"), `"`)),
		DeleteMarker: response.Header.Get("X-Amz-Delete-Marker") == "true", Expires: response.Header.Get("X-Amz-Expiration") != "", Body: body,
	}
	var told document
	if xml.Unmarshal(body, &told) != nil {
		told = document{}
	}
	if told.XMLName.Local == "Error" || response.StatusCode >= 300 {
		answer.Body, answer.Code = nil, codeOf(told)
		return answer
	}
	answer.UploadID = identifier(told.UploadID)
	switch {
	case told.XMLName.Local == "LegalHold" && told.Status == "OFF":
		answer.Lock = Unlocked
	case told.XMLName.Local == "LegalHold" && told.Status == "ON", told.XMLName.Local == "Retention" && slices.Contains([]string{"GOVERNANCE", "COMPLIANCE"}, told.Mode):
		answer.Lock = Locked
	}
	return answer
}

func codeOf(told document) string {
	message := strings.ToLower(told.Message)
	switch {
	case told.Code == "InvalidRequest" && slices.ContainsFunc(missingBucketLock, func(start string) bool { return strings.HasPrefix(message, start) }):
		return NoBucketLock
	case slices.Contains(codes, told.Code):
		return told.Code
	}
	return Other
}

func NamesBelow(prefix string) Request {
	return Request{Method: http.MethodGet, Query: url.Values{"list-type": {"2"}, "prefix": {prefix}, "max-keys": {namesInAnAnswer}}}
}

func (a Answer) Names(prefix string) (names []string, all bool) {
	var listed struct {
		XMLName   xml.Name `xml:"ListBucketResult"`
		Truncated bool     `xml:"IsTruncated"`
		Objects   []struct {
			Key string `xml:"Key"`
		} `xml:"Contents"`
	}
	if xml.Unmarshal(a.Body, &listed) != nil {
		return nil, false
	}
	for _, object := range listed.Objects {
		names = append(names, strings.TrimPrefix(object.Key, prefix))
	}
	return names, !listed.Truncated
}

var identifiers = regexp.MustCompile(`^[A-Za-z0-9._~+/=-]+$`)

func identifier(text string) string {
	if text == unversioned || len(text) > longestIdentifier || !identifiers.MatchString(text) {
		return ""
	}
	return text
}
