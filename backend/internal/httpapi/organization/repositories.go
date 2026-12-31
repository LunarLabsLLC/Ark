package organization

import (
	"net/http"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport"
	"github.com/LunarLabsLLC/Ark/backend/internal/repositories"
	"github.com/LunarLabsLLC/Ark/backend/internal/repositories/kit"
)

const (
	recoveryKit   = "/recovery-kit"
	oneRepository = "/repositories/{repository}"
)

func (h handlers) placesForBackups() []router.Route {
	deliver := accepting(0, sensitive(http.MethodPost, recoveryKit, authz.EncryptionManage, "recovery_kit.deliver", h.deliverKit))
	deliver.New = true
	return []router.Route{
		show(recoveryKit, authz.RepositoryManage, transport.Show(h.kit)),
		deliver,
		sensitive(http.MethodDelete, recoveryKit, authz.EncryptionManage, "recovery_kit.void", transport.Do(h.voidKit)),
		sensitive(http.MethodPost, recoveryKit+"/acceptance", authz.EncryptionManage, "recovery_kit.accept", transport.Change(http.StatusOK, h.acceptKit)),
		show("/recovery-inventory", authz.EncryptionManage, transport.Show(h.inventory)),
		list("/repositories", authz.BackupRead, page(h.repositories.List)),
		sensitive(http.MethodPost, "/repositories", authz.RepositoryManage, "repository.create", transport.Change(http.StatusAccepted, h.createRepository)),
		show(oneRepository, authz.BackupRead, transport.Show(h.repository)),
		accepting(0, sensitive(http.MethodPost, oneRepository+"/key-checks", authz.RepositoryManage, "repository.check_key_files", h.checkKeyFiles)),
	}
}

func (h handlers) kit(rq *transport.Request) (kit.Kit, error) {
	return h.kits.Find(rq.Context(), rq.Grant)
}

func (h handlers) deliverKit(rq *transport.Request) error {
	delivery, err := h.kits.Deliver(rq.Context(), rq.Grant)
	return transport.Answer(rq, http.StatusCreated, delivery, err)
}

func (h handlers) voidKit(rq *transport.Request) error {
	return h.kits.Void(rq.Context(), rq.Grant)
}

func (h handlers) acceptKit(rq *transport.Request, body kit.Acceptance) (kit.Kit, error) {
	return h.kits.Accept(rq.Context(), rq.Grant, body)
}

func (h handlers) inventory(rq *transport.Request) (repositories.Inventory, error) {
	return h.repositories.Inventory(rq.Context(), rq.Grant)
}

func (h handlers) repository(rq *transport.Request) (repositories.Repository, error) {
	return h.repositories.Find(rq.Context(), rq.Grant, rq.PathValue("repository"))
}

func (h handlers) createRepository(rq *transport.Request, body repositories.Order) (repositories.Repository, error) {
	return h.repositories.Create(rq.Context(), rq.Grant, body)
}

func (h handlers) checkKeyFiles(rq *transport.Request) error {
	about, err := h.repositories.CheckKeyFiles(rq.Context(), rq.Grant, rq.PathValue("repository"))
	return transport.Answer(rq, http.StatusAccepted, about, err)
}
