package app_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/egress"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/sealing"
	"github.com/LunarLabsLLC/Ark/backend/internal/runner"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3/s3test"
)

func TestKitDrill(t *testing.T) {
	folder := os.Getenv("ARK_KIT_DRILL")
	if folder == "" {
		t.Skip("requires the machines of tests/recovery/kit.sh")
	}
	var given struct {
		Kind, Address, Bucket, Prefix string
		Reader, Maintenance           s3test.Key
	}
	raw, err := os.ReadFile(filepath.Join(folder, "given.json"))
	if err != nil || json.Unmarshal(raw, &given) != nil {
		t.Fatal("the drill gave no storage")
	}

	db := migrated(t)
	cfg := configure(t, db.application.String())
	cfg.PrivateTargets = []string{strings.TrimPrefix(given.Address, "https://")}
	programs := starting(approvedFor(given.Kind, runner.Run))
	s := populated(t, launchWith(t, db, cfg, egress.Internet(), connect(t, db.application.String()), programs), online(t))
	provider := given.Kind + "-drill"
	s.operate("record-address", given.Address, provider)
	s.operate("record-bucket", provider, given.Bucket, s.home.slug)

	body := s.newStorage(s.home)
	maps.Copy(body, object{"provider": provider, "address": given.Address, "bucket": given.Bucket, "prefix": given.Prefix, "reader": keyOf(given.Reader), "maintenance": keyOf(given.Maintenance)})
	p := place{scene: s, org: s.home, owner: s.person(s.home, authz.RoleOwner), bucket: given.Bucket}
	p.id = read[storages.Storage](t, p.owner.must(http.MethodPost, s.home.at("/storages"), body)).ID
	p.at = s.home.at("/storages/" + p.id)
	told(t, "the storage of the drill", p.test(), "tested", "passed", "")

	files := map[string]string{"recovery-password": p.owner.holdsKit(s.home)}
	vault, err := sealing.New(cfg.SecretKey)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"web", "db"} {
		made := p.orders(name)
		p.tested()
		ready := made.is(name, "ready", "")
		var sealed []byte
		if err := s.pool.QueryRow(t.Context(), `SELECT sealed_password FROM repositories WHERE id = $1`, made.id).Scan(&sealed); err != nil {
			t.Fatal(err)
		}
		daily, err := vault.Open(sealing.Place{Table: "repositories", Column: "sealed_password", Row: made.id}, sealed)
		if err != nil {
			t.Fatal(err)
		}
		files["daily-"+name] = daily.Reveal()
		t.Logf("%s is %s with %d key files at %s", name, ready.State, len(ready.KeyFiles), ready.Location)
	}
	files["inventory.json"] = p.owner.must(http.MethodGet, s.home.at("/recovery-inventory"), nil).body
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
