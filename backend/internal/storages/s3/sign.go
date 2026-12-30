package s3

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"slices"
	"strings"
	"time"
)

const (
	algorithm  = "AWS4-HMAC-SHA256"
	timeFormat = "20060102T150405Z"
	dayFormat  = "20060102"
)

func sign(r *http.Request, body []byte, region string, key Key, at time.Time) {
	at = at.UTC()
	sum := sha256.Sum256(body)
	content := hex.EncodeToString(sum[:])
	r.Header.Set("X-Amz-Date", at.Format(timeFormat))
	r.Header.Set("X-Amz-Content-Sha256", content)
	if token := key.SessionToken.Reveal(); token != "" {
		r.Header.Set("X-Amz-Security-Token", token)
	}
	signed := map[string]string{"host": r.URL.Host}
	for name := range r.Header {
		signed[strings.ToLower(name)] = strings.TrimSpace(r.Header.Get(name))
	}
	names := make([]string, 0, len(signed))
	for name := range signed {
		names = append(names, name)
	}
	slices.Sort(names)
	var headers strings.Builder
	for _, name := range names {
		headers.WriteString(name + ":" + signed[name] + "\n")
	}
	listed := strings.Join(names, ";")
	canonical := strings.Join([]string{r.Method, r.URL.EscapedPath(), r.URL.RawQuery, headers.String(), listed, content}, "\n")
	digest := sha256.Sum256([]byte(canonical))
	scope := strings.Join([]string{at.Format(dayFormat), region, "s3", "aws4_request"}, "/")
	derived := []byte("AWS4" + key.SecretAccessKey.Reveal())
	for part := range strings.SplitSeq(scope, "/") {
		derived = mac(derived, part)
	}
	signature := hex.EncodeToString(mac(derived, strings.Join([]string{algorithm, at.Format(timeFormat), scope, hex.EncodeToString(digest[:])}, "\n")))
	r.Header.Set("Authorization", algorithm+" Credential="+key.AccessKeyID.Reveal()+"/"+scope+", SignedHeaders="+listed+", Signature="+signature)
}

func mac(key []byte, text string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(text))
	return h.Sum(nil)
}
