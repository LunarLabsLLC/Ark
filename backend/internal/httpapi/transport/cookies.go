package transport

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"time"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
)

const (
	SessionCookie = "__Host-ark_session"
	AttemptCookie = "__Host-ark_sign_in"
)

func (rq *Request) setCookie(name string, value secret.Secret, expires time.Time, site http.SameSite) {
	cookie := &http.Cookie{Name: name, Value: value.Reveal(), Path: "/", Expires: expires, HttpOnly: true, Secure: true, SameSite: site}
	if cookie.Value == "" {
		cookie.MaxAge = -1
	}
	http.SetCookie(rq.W, cookie)
}

func (rq *Request) KeepSession(value secret.Secret, expires time.Time) {
	rq.setCookie(SessionCookie, value, expires, http.SameSiteStrictMode)
	rq.DropAttempt()
}

func (rq *Request) DropSession() {
	rq.setCookie(SessionCookie, secret.Secret{}, time.Time{}, http.SameSiteStrictMode)
}

func (rq *Request) KeepAttempt(value secret.Secret, expires time.Time) {
	rq.setCookie(AttemptCookie, value, expires, http.SameSiteLaxMode)
}

func (rq *Request) DropAttempt() {
	rq.setCookie(AttemptCookie, secret.Secret{}, time.Time{}, http.SameSiteLaxMode)
}

func CSRFToken(held secret.Secret) string {
	if held.Reveal() == "" {
		return ""
	}
	mac := hmac.New(sha256.New, []byte(held.Reveal()))
	mac.Write([]byte("ark/csrf/v1"))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func ProvesOrigin(held secret.Secret, sent string) bool {
	expected := CSRFToken(held)
	return expected != "" && subtle.ConstantTimeCompare([]byte(sent), []byte(expected)) == 1
}
