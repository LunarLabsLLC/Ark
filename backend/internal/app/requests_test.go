package app_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/openid/openidtest"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/passkeys/passkeytest"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3/s3test"
)

type object = map[string]any

const nextPassword = "marked-next-password-of-a-person"

func soon() string { return time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339) }

func (v *visitor) role(permissions ...authz.Permission) object {
	return object{"name": unique("Role"), "description": "", "permissions": permissions}
}

func (v *visitor) label() object {
	return object{"name": unique("Label"), "description": ""}
}

func (v *visitor) newKey() object {
	return object{"name": unique("Key"), "scopes": []string{"org:read"}, "project_id": nil, "expires_at": soon()}
}

func (v *visitor) serviceAccount() object {
	return object{"name": unique("Machine"), "description": "", "role_id": v.roleID("viewer"), "disabled": false}
}

var requests = map[string]func(v *visitor) any{
	"POST /api/v1/setup": func(*visitor) any {
		return object{"secret": setupSecret, "email": unique("first") + "@example.com", "name": "First", "password": rightPassword}
	},
	"POST /api/v1/auth/sign-in": func(v *visitor) any {
		return object{"email": v.person(v.home, "viewer").email, "password": rightPassword}
	},
	"POST /api/v1/auth/invitations/preview": func(v *visitor) any {
		return object{"token": v.invitation(unique("invited") + "@example.com")}
	},
	"POST /api/v1/auth/invitations/register": func(v *visitor) any {
		return object{"token": v.invitation(unique("invited") + "@example.com"), "name": "Invited", "password": rightPassword}
	},
	"POST /api/v1/auth/providers/{provider}/start": func(*visitor) any { return object{} },
	"GET /api/v1/auth/providers/{provider}/callback": func(v *visitor) any {
		v.connected(v.person(v.home, "viewer"), v.values["provider"])
		v.link = v.leave(object{})
		return nil
	},
	"DELETE /api/v1/auth/attempt": func(v *visitor) any {
		v.must(http.MethodPost, "/api/v1/auth/passkey/challenge", nil)
		return nil
	},
	"POST /api/v1/auth/attempt/register": func(v *visitor) any {
		email := unique("invited") + "@example.com"
		held := v.invitation(email)
		v.values["provider"] = v.provider()
		v.idp.SignInAs(openidtest.Claims{"sub": unique("subject"), "email": email, "email_verified": true, "name": "Invited"})
		v.must(http.MethodGet, v.leave(object{"invitation": held}), nil)
		return object{"name": "Invited"}
	},
	"POST /api/v1/auth/attempt/code": func(v *visitor) any {
		person := v.person(v.home, "viewer")
		codes := person.addApp()
		v.must(http.MethodPost, "/api/v1/auth/sign-in", object{"email": person.email, "password": rightPassword})
		return object{"method": "recovery_code", "code": codes[0]}
	},
	"POST /api/v1/auth/attempt/passkey": func(v *visitor) any {
		device := v.awaitPasskey()
		return object{"credential": device.Sign(v.challenge("/api/v1/auth/attempt/passkey/challenge"))}
	},
	"POST /api/v1/auth/attempt/passkey/challenge": func(v *visitor) any {
		v.awaitPasskey()
		return nil
	},
	"POST /api/v1/invitations/accept": func(v *visitor) any {
		v.org = v.other
		return object{"token": v.invitation(v.email)}
	},
	"PATCH /api/v1/me":        func(*visitor) any { return object{"name": "Another"} },
	"PUT /api/v1/me/password": func(*visitor) any { return object{"current_password": rightPassword, "new_password": nextPassword} },
	"DELETE /api/v1/me/providers/{provider}": func(v *visitor) any {
		v.connected(v.browser, v.values["provider"])
		return nil
	},
	"POST /api/v1/me/authenticator-app/confirm": func(v *visitor) any {
		return object{"code": code(v.t, v.startApp(), 0)}
	},
	"DELETE /api/v1/me/authenticator-app": func(v *visitor) any {
		v.addApp()
		return nil
	},
	"POST /api/v1/me/passkeys": func(v *visitor) any {
		return object{"name": "Key", "credential": passkeytest.New(v.t, publicURL).Create(v.challenge("/api/v1/me/passkeys/challenge"))}
	},
	"PATCH /api/v1/me/passkeys/{passkey}": func(v *visitor) any {
		v.addPasskey()
		return object{"name": "Another"}
	},
	"DELETE /api/v1/me/passkeys/{passkey}": func(v *visitor) any {
		v.addPasskey()
		return nil
	},
	"POST /api/v1/me/recovery-codes": func(v *visitor) any {
		v.addApp()
		return nil
	},

	"PATCH /api/v1/orgs/{org}":                  func(*visitor) any { return object{"name": "Another"} },
	"PUT /api/v1/orgs/{org}/two-step":           func(*visitor) any { return object{"required": false} },
	"POST /api/v1/orgs/{org}/roles":             func(v *visitor) any { return v.role(authz.OrgRead, authz.BackupRead) },
	"PUT /api/v1/orgs/{org}/roles/{role}":       func(v *visitor) any { return v.role(authz.OrgRead) },
	"PATCH /api/v1/orgs/{org}/members/{member}": func(v *visitor) any { return object{"role_id": v.roleID("operator")} },
	"POST /api/v1/orgs/{org}/invitations": func(v *visitor) any {
		return object{"email": unique("invited") + "@example.com", "role_id": v.roleID("viewer")}
	},
	"POST /api/v1/orgs/{org}/teams":                                       func(v *visitor) any { return v.label() },
	"PATCH /api/v1/orgs/{org}/teams/{team}":                               func(v *visitor) any { return v.label() },
	"POST /api/v1/orgs/{org}/teams/{team}/members":                        func(v *visitor) any { return object{"user_id": v.person(v.org, "viewer").userID} },
	"PATCH /api/v1/orgs/{org}/projects/{project}":                         func(v *visitor) any { return v.label() },
	"POST /api/v1/orgs/{org}/service-accounts":                            func(v *visitor) any { return v.serviceAccount() },
	"POST /api/v1/orgs/{org}/api-keys":                                    func(v *visitor) any { return v.newKey() },
	"PUT /api/v1/orgs/{org}/service-accounts/{service_account}":           func(v *visitor) any { return v.serviceAccount() },
	"POST /api/v1/orgs/{org}/service-accounts/{service_account}/api-keys": func(v *visitor) any { return v.newKey() },
	"POST /api/v1/orgs/{org}/projects": func(v *visitor) any {
		project := v.label()
		project["slug"] = strings.ToLower(unique("project"))
		return project
	},
	"PUT /api/v1/orgs/{org}/projects/{project}/access": func(v *visitor) any {
		return object{"holder": object{"type": "member", "id": v.person(v.org, "project-member").userID}, "role_id": v.roleID("viewer")}
	},
	"POST /api/v1/orgs/{org}/projects/{project}/agents": func(*visitor) any { return object{"name": unique("Machine")} },
	"POST " + oneAgent + "/confirmation":                func(v *visitor) any { return object{"fingerprint": v.fingerprint} },
	"POST /api/v1/orgs/{org}/storages":                  func(v *visitor) any { return v.newStorage(v.org) },
	"PATCH /api/v1/orgs/{org}/storages/{storage}":       func(*visitor) any { return object{"name": unique("Storage"), "address": s3test.Second} },
	"POST /api/v1/orgs/{org}/storages/{storage}/credentials": func(v *visitor) any {
		return object{"identity": "reader", "key": keyOf(v.store.NewKey("reader", s3test.Reader)), "bypass_denied": true}
	},
	"POST /api/v1/orgs/{org}/recovery-kit/acceptance": func(v *visitor) any { return acceptance(v.sealedKit(v.org, v.userID)) },
	"POST /api/v1/orgs/{org}/repositories": func(v *visitor) any {
		p := v.register(v.org)
		p.passes()
		v.acceptedKit(v.org)
		return object{"name": "one", "storage_id": p.id}
	},

	"POST /api/v1/admin/organizations": func(*visitor) any { return object{"name": unique("Organization")} },
	"POST /api/v1/admin/sign-in-providers": func(*visitor) any {
		return object{"name": "Provider", "issuer": openidtest.IssuerNamed(unique("p")), "client_id": openidtest.ClientID, "client_secret": openidtest.ClientSecret}
	},
	"PATCH /api/v1/admin/sign-in-providers/{provider}": func(*visitor) any {
		return object{"name": "Another", "client_id": openidtest.ClientID, "client_secret": openidtest.ClientSecret, "enabled": false}
	},
}

func (v *visitor) body(route router.Route) any {
	v.t.Helper()
	request, known := requests[route.Pattern()]
	if !known {
		if route.MaxBody > 0 {
			v.t.Fatalf("this test needs a valid body for %s", route.Pattern())
		}
		return nil
	}
	return request(v)
}

func (b *browser) startApp() (key string) {
	b.t.Helper()
	return read[struct{ Secret string }](b.t, b.must(http.MethodPost, "/api/v1/me/authenticator-app", nil)).Secret
}

func code(t *testing.T, key string, later time.Duration) string {
	t.Helper()
	typed, err := totp.GenerateCode(key, time.Now().Add(later))
	if err != nil {
		t.Fatal(err)
	}
	return typed
}

type recoveryCodes struct {
	Codes []string `json:"recovery_codes"`
}

func (b *browser) addApp() []string {
	b.t.Helper()
	return read[recoveryCodes](b.t, b.must(http.MethodPost, "/api/v1/me/authenticator-app/confirm", object{"code": code(b.t, b.startApp(), 0)})).Codes
}

func (b *browser) challenge(path string) json.RawMessage {
	b.t.Helper()
	return read[struct{ Options json.RawMessage }](b.t, b.must(http.MethodPost, path, nil)).Options
}

func (b *browser) addsPasskey() *passkeytest.Device {
	b.t.Helper()
	device := passkeytest.New(b.t, publicURL)
	b.must(http.MethodPost, "/api/v1/me/passkeys", object{"name": "Key", "credential": device.Create(b.challenge("/api/v1/me/passkeys/challenge"))})
	return device
}

func (v *visitor) addPasskey() {
	v.t.Helper()
	v.addsPasskey()
	v.values["passkey"] = v.value(`SELECT id::text FROM passkeys WHERE user_id = $1`, v.userID)
}

func (v *visitor) awaitPasskey() *passkeytest.Device {
	v.t.Helper()
	person := v.person(v.home, "viewer")
	device := person.addsPasskey()
	v.must(http.MethodPost, "/api/v1/auth/sign-in", object{"email": person.email, "password": rightPassword})
	return device
}

func (v *visitor) connected(person *browser, providerID string) {
	v.t.Helper()
	subject := unique("subject")
	v.run(`INSERT INTO user_identities (provider_id, subject, user_id, email) VALUES ($1, $2, $3, $4)`, providerID, subject, person.userID, person.email)
	v.idp.SignInAs(openidtest.Claims{"sub": subject, "email": person.email, "email_verified": true, "name": person.name})
}

func (v *visitor) leave(body object) (back string) {
	v.t.Helper()
	started := v.must(http.MethodPost, "/api/v1/auth/providers/"+v.values["provider"]+"/start", body)
	return v.idp.Authorize(v.t, read[struct{ Address string }](v.t, started).Address).RequestURI()
}

func background() context.Context { return context.Background() }
