package runner

import (
	"testing"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/egress"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/bucket"
	"github.com/LunarLabsLLC/Ark/packages/engine"
)

func TestNotConnected(t *testing.T) {
	job := Job{Profile: engine.Create, Place: bucket.Place{Provider: "minio", Address: "https://storage.test:9000", Bucket: "drill", Prefix: "repo/"}}
	check(t, t.Context(), job, egress.Internet(), engine.NotConnected)
}
