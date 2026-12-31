package runner

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/egress"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/bucket"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3"
	"github.com/LunarLabsLLC/Ark/packages/engine"
)

func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "recorder" {
		record()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "probe" {
		probe()
		return
	}
	if len(os.Args) == 2 && strings.HasPrefix(os.Args[1], "engine-") {
		profile := engine.Profile(strings.TrimPrefix(os.Args[1], "engine-"))
		test := engine.New([]engine.Approval{{Platform: engine.Platform(), Digest: engine.Digest}})
		if test.Ready(profile) == engine.Complete {
			if problem := confined(profile); problem != "" {
				_, _ = os.Stdin.Write([]byte{0})
				_ = json.NewEncoder(os.Stdin).Encode(engine.Result{Code: engine.Code(problem)})
				os.Exit(1)
			}
		}
		if Serve(context.Background(), test, profile) != nil {
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func fixture(t *testing.T, profile engine.Profile) Job {
	t.Helper()
	file := "reader"
	if profile == engine.Backup {
		file = "writer"
	}
	raw, err := os.ReadFile("/fixtures/" + file)
	var keys struct{ AccessKey, SecretKey string }
	if err != nil || json.Unmarshal(raw, &keys) != nil || keys.AccessKey == "" || keys.SecretKey == "" {
		t.Fatal("no test identity")
	}
	return Job{
		Profile: profile,
		Place:   bucket.Place{Provider: "minio", Address: "https://storage.test:9000", Bucket: "drill", Prefix: "repo/"},
		KeyFile: "/fixtures/password",
		Key:     s3.Key{AccessKeyID: secret.New(keys.AccessKey), SecretAccessKey: secret.New(keys.SecretKey)},
	}
}

func check(t *testing.T, ctx context.Context, job Job, network egress.Network, want engine.Code) engine.Result {
	t.Helper()
	result := Run(ctx, job, network, policy)
	if result.Code != want {
		t.Fatalf("%s: got %q, want %q", job.Profile, result.Code, want)
	}
	return result
}

func TestProfiles(t *testing.T) {
	suite := os.Getenv("ARK_ENGINE_DRILL")
	if suite == "" {
		t.Skip("requires the systemd drill")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	network := egress.Internet()
	backup := fixture(t, engine.Backup)
	reader := fixture(t, engine.Check)
	switch suite {
	case "closed":
		t.Run("engine-no-isolation", func(t *testing.T) {
			check(t, ctx, backup, network, engine.Closed)
			check(t, ctx, reader, network, engine.Closed)
			test := engine.New([]engine.Approval{{Platform: engine.Platform(), Digest: engine.Digest}})
			for _, profile := range []engine.Profile{engine.Backup, engine.Check} {
				if test.Run(ctx, profile, engine.Repository{}).Code != engine.NoPID {
					t.Fatal("outside the unit, missing PID namespace not detected")
				}
			}
			t.Log(engine.NoPID)
		})
	case "full":
		t.Run("engine-full-profile", func(t *testing.T) {
			t.Setenv("NO_PROXY", "*")
			t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
			result := check(t, ctx, backup, network, engine.Complete)
			if result.Files != 1 || result.Bytes != 8<<20 || len(result.Snapshot) != 64 {
				t.Fatal("wrong snapshot, source count or size")
			}
			check(t, ctx, reader, network, engine.Complete)
			t.Log("one root-only 8 MiB file, full snapshot ID found, check --read-data passed")
		})
		t.Run("engine-other-ways-out", otherWays)
		t.Run("engine-other-job", otherJob)
		waitForExit(t)
	case "transfer":
		for _, profile := range []engine.Profile{engine.Check, engine.Backup} {
			t.Run("engine-proxy-ends/"+string(profile), func(t *testing.T) { proxyEnds(t, profile) })
			t.Run("engine-output-is-untrusted/"+string(profile), func(t *testing.T) { output(t, profile) })
		}
		waitForExit(t)
	case "wrong":
		t.Run("engine-wrong-checksum", func(t *testing.T) {
			check(t, ctx, backup, network, engine.BadChecksum)
			check(t, ctx, reader, network, engine.BadChecksum)
		})
	default:
		want := map[string]engine.Code{
			"PrivatePIDs": engine.NoPID, "PrivateNetwork": engine.NoNetwork, "TemporaryFileSystem": engine.NoMount,
			"SystemCallFilter": engine.NoFilter, "RestrictAddressFamilies": engine.NoFamilies,
			"PrivateDevices": engine.NoDevices, "PrivateIPC": engine.NoIPC, "RestrictNamespaces": engine.NoNamespaces,
			"User": engine.NoProfile, "CapabilityBoundingSet": engine.NoProfile,
		}[suite]
		if want == "" {
			t.Fatal("unknown drill")
		}
		t.Run("engine-no-isolation/"+suite, func(t *testing.T) {
			check(t, ctx, backup, network, want)
			check(t, ctx, reader, network, want)
			t.Logf("backup and check refused: %s", want)
		})
	}
}
