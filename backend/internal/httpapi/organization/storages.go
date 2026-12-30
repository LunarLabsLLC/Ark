package organization

import (
	"net/http"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/paging"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/bucket"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/credential"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/probe"
)

const (
	oneStorage  = "/storages/{storage}"
	storageBody = 32 << 10
)

func (h handlers) placesToStore() []router.Route {
	every := list("/storages", authz.BackupRead, transport.Show(h.everyStorage))
	every.Query = []string{"removed"}
	lookup := show("/bucket-check", authz.RepositoryManage, transport.Show(h.lookUpBucket))
	lookup.Query = []string{"address", "bucket", "prefix", "provider"}
	return []router.Route{
		every, lookup,
		accepting(storageBody, sensitive(http.MethodPost, "/storages", authz.RepositoryManage, "storage.create", transport.Change(http.StatusCreated, h.addStorage))),
		show(oneStorage, authz.BackupRead, transport.Show(h.storage)),
		sensitive(http.MethodPatch, oneStorage, authz.RepositoryManage, "storage.update", transport.Change(http.StatusOK, h.changeStorage)),
		sensitive(http.MethodDelete, oneStorage, authz.RepositoryManage, "storage.remove", remove("storage", h.storages.Remove)),
		list(oneStorage+"/credentials", authz.RepositoryManage, transport.Show(h.storageCredentials)),
		accepting(storageBody, sensitive(http.MethodPost, oneStorage+"/credentials", authz.RepositoryManage, "storage.credential", transport.Change(http.StatusCreated, h.replaceCredential))),
		list(oneStorage+"/tests", authz.BackupRead, transport.Show(h.storageTests)),
		accepting(0, sensitive(http.MethodPost, oneStorage+"/tests", authz.RepositoryManage, "storage.test", h.testStorage)),
	}
}

func accepting(bytes int64, route router.Route) router.Route {
	route.MaxBody = bytes
	return route
}

func (h handlers) everyStorage(rq *transport.Request) (paging.List[storages.Storage], error) {
	removed := rq.URL.Query().Get("removed")
	if removed != "" && removed != "true" && removed != "false" {
		return paging.List[storages.Storage]{}, problem.InvalidField("removed", "must be true or false")
	}
	return h.storages.List(rq.Context(), rq.Grant, removed == "true", rq.Page)
}

func (h handlers) lookUpBucket(rq *transport.Request) (storages.Lookup, error) {
	asked := rq.URL.Query()
	return h.storages.LookUp(rq.Context(), rq.Grant, bucket.Place{
		Provider: asked.Get("provider"), Address: asked.Get("address"), Bucket: asked.Get("bucket"), Prefix: asked.Get("prefix"),
	})
}

func (h handlers) storage(rq *transport.Request) (storages.Storage, error) {
	return h.storages.Find(rq.Context(), rq.Grant, rq.PathValue("storage"))
}

func (h handlers) addStorage(rq *transport.Request, body storages.NewStorage) (storages.Storage, error) {
	return h.storages.Register(rq.Context(), rq.Grant, body)
}

func (h handlers) changeStorage(rq *transport.Request, body storages.Change) (storages.Storage, error) {
	return h.storages.Change(rq.Context(), rq.Grant, rq.PathValue("storage"), body)
}

func (h handlers) storageCredentials(rq *transport.Request) (paging.List[credential.Credential], error) {
	return h.storages.Credentials(rq.Context(), rq.Grant, rq.PathValue("storage"), rq.Page)
}

func (h handlers) replaceCredential(rq *transport.Request, body storages.Replacement) (credential.Credential, error) {
	return h.storages.Replace(rq.Context(), rq.Grant, rq.PathValue("storage"), body)
}

func (h handlers) storageTests(rq *transport.Request) (paging.List[probe.Test], error) {
	return h.storages.Tests(rq.Context(), rq.Grant, rq.PathValue("storage"), rq.Page)
}

func (h handlers) testStorage(rq *transport.Request) error {
	test, err := h.storages.Order(rq.Context(), rq.Grant, rq.PathValue("storage"))
	return transport.Answer(rq, http.StatusAccepted, test, err)
}
