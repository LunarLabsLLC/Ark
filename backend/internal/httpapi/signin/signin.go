package signin

import (
	"encoding/json"
	"net/http"

	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/account"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/providers"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/tenancy"
)

const (
	maxBody       = 8 << 10
	maxCredential = 64 << 10
)

type handlers struct {
	accounts *identity.Service
}

func Routes(accounts *identity.Service) []router.Route {
	h := handlers{accounts}
	return []router.Route{
		{Method: http.MethodGet, Path: "/api/v1/auth/config", Access: router.AtSignIn, Handler: transport.Show(h.config)},
		{Method: http.MethodPost, Path: "/api/v1/setup", Access: router.AtSignIn, Action: "instance.set_up", MaxBody: maxBody, Handler: h.setUp},
		{Method: http.MethodPost, Path: "/api/v1/auth/sign-in", Access: router.AtSignIn, Action: "session.start", MaxBody: maxBody, Handler: h.signIn},
		{Method: http.MethodPost, Path: "/api/v1/auth/invitations/preview", Access: router.AtSignIn, MaxBody: maxBody, Handler: transport.Change(http.StatusOK, h.preview)},
		{Method: http.MethodPost, Path: "/api/v1/auth/invitations/register", Access: router.AtSignIn, Action: "account.create", MaxBody: maxBody, Handler: h.register},
		{Method: http.MethodPost, Path: "/api/v1/auth/passkey/challenge", Access: router.AtSignIn, Handler: h.passkeyChallenge},
		{Method: http.MethodPost, Path: "/api/v1/auth/providers/{provider}/start", Access: router.AtSignIn, MaxBody: maxBody, Handler: h.startAtProvider},
		{
			Method: http.MethodGet, Path: "/api/v1/auth/providers/{provider}/callback", Access: router.AtSignIn,
			Query: []string{"code", "error", "iss", "state"}, Handler: h.returnFromProvider,
		},
		{Method: http.MethodGet, Path: "/api/v1/auth/attempt", Access: router.AtSignIn, Handler: transport.Show(h.attempt)},
		{Method: http.MethodDelete, Path: "/api/v1/auth/attempt", Access: router.DuringSignIn, Action: "session.start", Handler: h.cancelAttempt},
		{Method: http.MethodPost, Path: "/api/v1/auth/attempt/register", Access: router.DuringSignIn, Action: "account.create", MaxBody: maxBody, Handler: h.registerWithProvider},
		{Method: http.MethodPost, Path: "/api/v1/auth/attempt/code", Access: router.DuringSignIn, Action: "session.start", MaxBody: maxBody, Handler: h.code},
		{Method: http.MethodPost, Path: "/api/v1/auth/attempt/passkey", Access: router.DuringSignIn, Action: "session.start", MaxBody: maxCredential, Handler: h.passkey},
		{Method: http.MethodPost, Path: "/api/v1/auth/attempt/passkey/challenge", Access: router.DuringSignIn, Handler: h.secondStepChallenge},
	}
}

type config struct {
	SetupOpen bool               `json:"setup_open"`
	Passkeys  bool               `json:"passkeys"`
	Providers []providers.Button `json:"providers"`
}

func (h handlers) config(rq *transport.Request) (config, error) {
	open, err := h.accounts.SetupOpen(rq.Context())
	if err != nil {
		return config{}, err
	}
	buttons, err := h.accounts.Providers.Buttons(rq.Context())
	return config{SetupOpen: open, Passkeys: h.accounts.Passkeys.Available(), Providers: buttons}, err
}

type arrived struct {
	Step      string           `json:"step"`
	Account   *account.Account `json:"account"`
	Methods   []string         `json:"methods"`
	CSRFToken string           `json:"csrf_token"`
}

func (h handlers) arrive(rq *transport.Request, in identity.SignIn, err error) error {
	if err != nil {
		return err
	}
	if next := in.SecondStep; next != nil {
		methods, err := h.accounts.TwoStep.Methods(rq.Context(), in.Account.ID)
		if err != nil {
			return err
		}
		rq.KeepAttempt(next.Token, next.ExpiresAt)
		return rq.JSON(http.StatusOK, arrived{Step: "second_step", Methods: methods, CSRFToken: transport.CSRFToken(next.Token)})
	}
	rq.KeepSession(in.Session.Token, in.Session.ExpiresAt)
	return rq.JSON(http.StatusOK, arrived{Step: "signed_in", Account: &in.Account, Methods: []string{}, CSRFToken: transport.CSRFToken(in.Session.Token)})
}

func (h handlers) setUp(rq *transport.Request) error {
	in, err := h.accounts.SetUp(rq.Context(), func() (identity.Claim, error) { return transport.DecodeIncomplete[identity.Claim](rq) }, rq.Session)
	return h.arrive(rq, in, err)
}

func (h handlers) signIn(rq *transport.Request) error {
	body, err := transport.Decode[struct {
		Email    string        `json:"email"`
		Password secret.Secret `json:"password"`
	}](rq)
	if err != nil {
		return err
	}
	in, err := h.accounts.SignInWithPassword(rq.Context(), body.Email, body.Password, rq.Session)
	return h.arrive(rq, in, err)
}

type invitation struct {
	Token secret.Secret `json:"token"`
}

func (h handlers) preview(rq *transport.Request, body invitation) (tenancy.Offer, error) {
	return h.accounts.PreviewInvitation(rq.Context(), body.Token)
}

func (h handlers) register(rq *transport.Request) error {
	body, err := transport.Decode[struct {
		Token    secret.Secret `json:"token"`
		Name     string        `json:"name"`
		Password secret.Secret `json:"password"`
	}](rq)
	if err != nil {
		return err
	}
	in, err := h.accounts.Register(rq.Context(), body.Token, body.Name, body.Password, rq.Session)
	return h.arrive(rq, in, err)
}

type challenge struct {
	Options   any    `json:"options"`
	CSRFToken string `json:"csrf_token"`
}

func (h handlers) passkeyChallenge(rq *transport.Request) error {
	options, started, err := h.accounts.StartPasskeySignIn(rq.Context())
	if err != nil {
		return err
	}
	rq.KeepAttempt(started.Token, started.ExpiresAt)
	return rq.JSON(http.StatusOK, challenge{Options: options, CSRFToken: transport.CSRFToken(started.Token)})
}

func (h handlers) startAtProvider(rq *transport.Request) error {
	body, err := transport.Decode[struct {
		Invitation secret.Secret `json:"invitation,omitzero"`
	}](rq)
	if err != nil {
		return err
	}
	address, started, err := h.accounts.StartAtProvider(rq.Context(), rq.PathValue("provider"), body.Invitation, rq.Session)
	return LeaveForProvider(rq, address, started, err)
}

func LeaveForProvider(rq *transport.Request, address string, started identity.NewAttempt, err error) error {
	if err != nil {
		return err
	}
	rq.KeepAttempt(started.Token, started.ExpiresAt)
	return rq.JSON(http.StatusOK, map[string]string{"address": address})
}

func (h handlers) returnFromProvider(rq *transport.Request) error {
	back, err := h.accounts.ReturnFromProvider(rq.Context(), rq.PathValue("provider"), rq.Attempt, rq.URL.Query())
	if err != nil {
		return err
	}
	page := "/sign-in"
	switch {
	case back.Session != nil:
		rq.KeepSession(back.Session.Token, back.Session.ExpiresAt)
		page = "/"
	case back.Attempt != nil:
		rq.KeepAttempt(back.Attempt.Token, back.Attempt.ExpiresAt)
	case back.Connecting:
		page = "/account"
	}
	rq.W.Header().Set("Location", page)
	rq.W.WriteHeader(http.StatusSeeOther)
	return nil
}

type attempt struct {
	identity.Attempt
	CSRFToken string `json:"csrf_token"`
}

func (h handlers) attempt(rq *transport.Request) (attempt, error) {
	found, err := h.accounts.Attempt(rq.Context(), rq.Attempt, rq.Session)
	return attempt{Attempt: found, CSRFToken: transport.CSRFToken(rq.Attempt)}, err
}

func (h handlers) cancelAttempt(rq *transport.Request) error {
	if err := h.accounts.CancelAttempt(rq.Context(), rq.Attempt); err != nil {
		return err
	}
	rq.DropAttempt()
	return rq.NoContent()
}

func (h handlers) registerWithProvider(rq *transport.Request) error {
	body, err := transport.Decode[struct {
		Name string `json:"name"`
	}](rq)
	if err != nil {
		return err
	}
	in, err := h.accounts.RegisterWithProvider(rq.Context(), rq.Attempt, body.Name, rq.Session)
	return h.arrive(rq, in, err)
}

func (h handlers) code(rq *transport.Request) error {
	body, err := transport.Decode[struct {
		Method string        `json:"method"`
		Code   secret.Secret `json:"code"`
	}](rq)
	if err != nil {
		return err
	}
	in, err := h.accounts.FinishWithCode(rq.Context(), rq.Attempt, body.Method, body.Code, rq.Session)
	return h.arrive(rq, in, err)
}

func (h handlers) passkey(rq *transport.Request) error {
	body, err := transport.Decode[struct {
		Credential json.RawMessage `json:"credential"`
	}](rq)
	if err != nil {
		return err
	}
	in, err := h.accounts.FinishWithPasskey(rq.Context(), rq.Attempt, body.Credential, rq.Session)
	return h.arrive(rq, in, err)
}

func (h handlers) secondStepChallenge(rq *transport.Request) error {
	options, err := h.accounts.StartSecondStepWithPasskey(rq.Context(), rq.Attempt)
	return transport.Answer(rq, http.StatusOK, challenge{Options: options, CSRFToken: transport.CSRFToken(rq.Attempt)}, err)
}
