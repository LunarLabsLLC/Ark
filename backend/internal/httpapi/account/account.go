package account

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/signin"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/account"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/sessions"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/twostep"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/paging"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
	"github.com/LunarLabsLLC/Ark/backend/internal/tenancy"
)

const (
	maxBody       = 8 << 10
	maxCredential = 64 << 10
)

type handlers struct {
	accounts      *identity.Service
	organizations *tenancy.Service
}

func Routes(accounts *identity.Service, organizations *tenancy.Service) []router.Route {
	h := handlers{accounts, organizations}
	return []router.Route{
		{Method: http.MethodPost, Path: "/api/v1/auth/sign-out", Access: router.SignedIn, Action: "session.end", Handler: h.signOut},
		{Method: http.MethodGet, Path: "/api/v1/orgs", Access: router.SignedIn, List: true, Handler: transport.Show(h.ownOrganizations)},
		{Method: http.MethodPost, Path: "/api/v1/invitations/accept", Access: router.SignedIn, Recent: true, Action: "member.join", MaxBody: maxBody, Handler: transport.DoWith(h.accept)},
		{Method: http.MethodGet, Path: "/api/v1/me", Access: router.SignedIn, Handler: transport.Show(h.show)},
		{Method: http.MethodPatch, Path: "/api/v1/me", Access: router.SignedIn, Action: "account.update", MaxBody: maxBody, Handler: transport.Change(http.StatusOK, h.rename)},
		{Method: http.MethodPut, Path: "/api/v1/me/password", Access: router.SignedIn, Recent: true, Action: "account.password_change", MaxBody: maxBody, Handler: transport.DoWith(h.changePassword)},
		{Method: http.MethodGet, Path: "/api/v1/me/sessions", Access: router.SignedIn, List: true, Handler: transport.Show(h.sessions)},
		{Method: http.MethodDelete, Path: "/api/v1/me/sessions", Access: router.SignedIn, Action: "session.end_others", Handler: transport.Do(h.endOtherSessions)},
		{Method: http.MethodDelete, Path: "/api/v1/me/sessions/{session}", Access: router.SignedIn, Action: "session.end", Handler: transport.Do(h.endSession)},
		{Method: http.MethodGet, Path: "/api/v1/me/sign-in-methods", Access: router.SignedIn, Handler: transport.Show(h.methods)},
		{Method: http.MethodPost, Path: "/api/v1/me/providers/{provider}/connect", Access: router.SignedIn, Recent: true, Action: "account.provider_connect_start", Handler: h.connect},
		{Method: http.MethodDelete, Path: "/api/v1/me/providers/{provider}", Access: router.SignedIn, Recent: true, Action: "account.provider_disconnect", Handler: transport.Do(h.disconnect)},
		{Method: http.MethodPost, Path: "/api/v1/me/authenticator-app", Access: router.SignedIn, Recent: true, Action: "authenticator_app.start", Handler: transport.Show(h.startApp)},
		{Method: http.MethodPost, Path: "/api/v1/me/authenticator-app/confirm", Access: router.SignedIn, Recent: true, Action: "authenticator_app.add", MaxBody: maxBody, Handler: transport.Change(http.StatusOK, h.confirmApp)},
		{Method: http.MethodDelete, Path: "/api/v1/me/authenticator-app", Access: router.SignedIn, Recent: true, Action: "authenticator_app.remove", Handler: transport.Do(h.removeApp)},
		{Method: http.MethodPost, Path: "/api/v1/me/passkeys/challenge", Access: router.SignedIn, Recent: true, Action: "passkey.start", Handler: transport.Show(h.startPasskey)},
		{Method: http.MethodPost, Path: "/api/v1/me/passkeys", Access: router.SignedIn, Recent: true, Action: "passkey.add", MaxBody: maxCredential, Handler: transport.Change(http.StatusCreated, h.addPasskey)},
		{Method: http.MethodPatch, Path: "/api/v1/me/passkeys/{passkey}", Access: router.SignedIn, Recent: true, Action: "passkey.update", MaxBody: maxBody, Handler: transport.DoWith(h.renamePasskey)},
		{Method: http.MethodDelete, Path: "/api/v1/me/passkeys/{passkey}", Access: router.SignedIn, Recent: true, Action: "passkey.remove", Handler: transport.Do(h.removePasskey)},
		{Method: http.MethodPost, Path: "/api/v1/me/recovery-codes", Access: router.SignedIn, Recent: true, Action: "recovery_codes.create", Handler: transport.Show(h.replaceCodes)},
	}
}

func (h handlers) signOut(rq *transport.Request) error {
	if err := h.accounts.Sessions.End(rq.Context(), rq.Principal(), rq.Principal().SessionID); err != nil {
		return err
	}
	rq.DropSession()
	return rq.NoContent()
}

func (h handlers) ownOrganizations(rq *transport.Request) (paging.List[tenancy.Organization], error) {
	return h.organizations.OrganizationsOf(rq.Context(), rq.Principal().UserID, rq.Page)
}

type invitation struct {
	Token secret.Secret `json:"token"`
}

func (h handlers) accept(rq *transport.Request, body invitation) error {
	return h.organizations.Accept(rq.Context(), rq.Principal(), token.Hash(body.Token.Reveal()))
}

type own struct {
	account.Account
	SignedInAt time.Time `json:"signed_in_at"`
	CSRFToken  string    `json:"csrf_token"`
}

func (h handlers) show(rq *transport.Request) (own, error) {
	found, err := h.accounts.Account(rq.Context(), rq.Principal())
	return own{Account: found, SignedInAt: rq.Principal().SignedInAt, CSRFToken: transport.CSRFToken(rq.Session)}, err
}

type named struct {
	Name string `json:"name"`
}

func (h handlers) rename(rq *transport.Request, body named) (account.Account, error) {
	return h.accounts.Rename(rq.Context(), rq.Principal(), body.Name)
}

type passwords struct {
	Current secret.Secret `json:"current_password"`
	New     secret.Secret `json:"new_password"`
}

func (h handlers) changePassword(rq *transport.Request, body passwords) error {
	return h.accounts.ChangePassword(rq.Context(), rq.Principal(), body.Current, body.New)
}

func (h handlers) sessions(rq *transport.Request) (paging.List[sessions.Session], error) {
	return h.accounts.Sessions.List(rq.Context(), rq.Principal(), rq.Page)
}

func (h handlers) endOtherSessions(rq *transport.Request) error {
	return h.accounts.Sessions.EndOthers(rq.Context(), rq.Principal())
}

func (h handlers) endSession(rq *transport.Request) error {
	return h.accounts.Sessions.End(rq.Context(), rq.Principal(), rq.PathValue("session"))
}

func (h handlers) methods(rq *transport.Request) (identity.SignInMethods, error) {
	return h.accounts.SignInMethods(rq.Context(), rq.Principal())
}

func (h handlers) connect(rq *transport.Request) error {
	address, started, err := h.accounts.StartConnecting(rq.Context(), rq.Principal(), rq.PathValue("provider"))
	return signin.LeaveForProvider(rq, address, started, err)
}

func (h handlers) disconnect(rq *transport.Request) error {
	return h.accounts.Disconnect(rq.Context(), rq.Principal(), rq.PathValue("provider"))
}

func (h handlers) startApp(rq *transport.Request) (twostep.Setup, error) {
	return h.accounts.TwoStep.StartApp(rq.Context(), rq.Principal())
}

type recoveryCodes struct {
	Codes []string `json:"recovery_codes"`
}

type code struct {
	Code secret.Secret `json:"code"`
}

func (h handlers) confirmApp(rq *transport.Request, body code) (recoveryCodes, error) {
	codes, err := h.accounts.TwoStep.ConfirmApp(rq.Context(), rq.Principal(), body.Code)
	return recoveryCodes{codes}, err
}

func (h handlers) removeApp(rq *transport.Request) error {
	return h.accounts.TwoStep.RemoveApp(rq.Context(), rq.Principal())
}

type challenge struct {
	Options any `json:"options"`
}

func (h handlers) startPasskey(rq *transport.Request) (challenge, error) {
	options, err := h.accounts.Passkeys.StartAdding(rq.Context(), rq.Principal())
	return challenge{options}, err
}

type newPasskey struct {
	Name       string          `json:"name"`
	Credential json.RawMessage `json:"credential"`
}

func (h handlers) addPasskey(rq *transport.Request, body newPasskey) (recoveryCodes, error) {
	codes, err := h.accounts.Passkeys.Add(rq.Context(), rq.Principal(), body.Name, body.Credential)
	return recoveryCodes{codes}, err
}

func (h handlers) renamePasskey(rq *transport.Request, body named) error {
	return h.accounts.Passkeys.Rename(rq.Context(), rq.Principal(), rq.PathValue("passkey"), body.Name)
}

func (h handlers) removePasskey(rq *transport.Request) error {
	return h.accounts.Passkeys.Remove(rq.Context(), rq.Principal(), rq.PathValue("passkey"))
}

func (h handlers) replaceCodes(rq *transport.Request) (recoveryCodes, error) {
	codes, err := h.accounts.TwoStep.ReplaceRecoveryCodes(rq.Context(), rq.Principal())
	return recoveryCodes{codes}, err
}
