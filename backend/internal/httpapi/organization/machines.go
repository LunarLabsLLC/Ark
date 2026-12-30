package organization

import (
	"net/http"

	"github.com/LunarLabsLLC/Ark/backend/internal/access"
	"github.com/LunarLabsLLC/Ark/backend/internal/apikeys"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport"
)

func (h handlers) machines() []router.Route {
	return []router.Route{
		list("/service-accounts", authz.MemberRead, page(h.access.ServiceAccounts)),
		sensitive(http.MethodPost, "/service-accounts", authz.ServiceAccountManage, "service_account.create", transport.Change(http.StatusCreated, h.createServiceAccount)),
		sensitive(http.MethodPut, "/service-accounts/{service_account}", authz.ServiceAccountManage, "service_account.update", transport.Change(http.StatusOK, h.updateServiceAccount)),
		sensitive(http.MethodDelete, "/service-accounts/{service_account}", authz.ServiceAccountManage, "service_account.delete", remove("service_account", h.access.DeleteServiceAccount)),
		sensitive(http.MethodPost, "/service-accounts/{service_account}/api-keys", authz.ServiceAccountManage, "api_key.create", transport.Change(http.StatusCreated, h.createServiceAccountKey)),

		list("/api-keys", authz.APIKeyRead, page(h.keys.List)),
		sensitive(http.MethodPost, "/api-keys", authz.APIKeyCreate, "api_key.create", transport.Change(http.StatusCreated, h.createKey)),
		sensitive(http.MethodDelete, "/api-keys/{api_key}", authz.OrgRead, "api_key.revoke", remove("api_key", h.keys.Revoke)),
	}
}

func (h handlers) createServiceAccount(rq *transport.Request, terms access.ServiceAccountTerms) (access.ServiceAccount, error) {
	return h.access.CreateServiceAccount(rq.Context(), rq.Grant, terms)
}

func (h handlers) updateServiceAccount(rq *transport.Request, terms access.ServiceAccountTerms) (access.ServiceAccount, error) {
	return h.access.UpdateServiceAccount(rq.Context(), rq.Grant, rq.PathValue("service_account"), terms)
}

type madeKey struct {
	apikeys.Key
	Secret string `json:"secret"`
}

func (h handlers) createKey(rq *transport.Request, terms apikeys.NewKey) (madeKey, error) {
	made, held, err := h.keys.Create(rq.Context(), rq.Grant, terms)
	return madeKey{Key: made, Secret: held.Reveal()}, err
}

func (h handlers) createServiceAccountKey(rq *transport.Request, terms apikeys.NewKey) (madeKey, error) {
	made, held, err := h.keys.CreateForServiceAccount(rq.Context(), rq.Grant, rq.PathValue("service_account"), terms)
	return madeKey{Key: made, Secret: held.Reveal()}, err
}
