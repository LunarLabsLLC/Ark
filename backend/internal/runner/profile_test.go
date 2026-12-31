package runner

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/egress"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/bucket"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3"
	"github.com/LunarLabsLLC/Ark/packages/engine"
)

func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "keyctl" {
		_, _, _ = unix.Syscall(unix.SYS_KEYCTL, 0, 0, 0)
		os.Exit(1)
	}
	if len(os.Args) == 2 && os.Args[1] == "memfd_create" {
		_, _ = unix.MemfdCreate("ark-drill", 0)
		os.Exit(1)
	}
	if len(os.Args) == 2 && os.Args[1] == "abort" {
		panic("drill abort")
	}
	if len(os.Args) == 5 && os.Args[1] == "policy" {
		policies := bucket.PoliciesFor(bucket.Place{Bucket: os.Args[3], Prefix: os.Args[4]})
		_, _ = os.Stdout.WriteString(map[string]string{"reader": policies.Reader, "maintenance": policies.Maintenance}[os.Args[2]])
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "front" {
		front(os.Args[2])
		return
	}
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
		if os.Getenv("ARK_ENGINE_CRASH") == "1" {
			if test.Ready(profile) == engine.Complete && crashChildren() {
				_, _ = os.Stdin.WriteString("ok")
			}
			return
		}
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

const (
	madeBelow     = "made/"
	madePasswords = "/fixtures/made"
)

var profileFiles = map[engine.Profile]string{engine.Backup: "writer", engine.Check: "reader", engine.Create: "maintenance"}

func fixture(t *testing.T, profile engine.Profile) Job {
	t.Helper()
	file := profileFiles[profile]
	raw, err := os.ReadFile("/fixtures/" + file)
	var keys struct{ AccessKey, SecretKey string }
	if err != nil || json.Unmarshal(raw, &keys) != nil || keys.AccessKey == "" || keys.SecretKey == "" {
		t.Fatal("no test identity")
	}
	job := Job{
		Profile: profile,
		Place:   bucket.Place{Provider: "minio", Address: "https://storage.test:9000", Bucket: "drill", Prefix: "repo/"},
		Key:     s3.Key{AccessKeyID: secret.New(keys.AccessKey), SecretAccessKey: secret.New(keys.SecretKey)},
	}
	if profile != engine.Create {
		job.KeyFile = "/fixtures/password"
		return job
	}
	job.Password, job.Recovery = secret.New(token.New()), secret.New(token.New())
	job.Place.Prefix = madeBelow + strings.ToLower(token.New()[:16]) + "/"
	made, err := os.OpenFile(madePasswords, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer made.Close()
	if _, err := made.WriteString(job.Password.Reveal() + "\n" + job.Recovery.Reveal() + "\n"); err != nil {
		t.Fatal(err)
	}
	return job
}

func opens(t *testing.T, ctx context.Context, made Job, password secret.Secret) {
	t.Helper()
	made.Profile, made.KeyFile, made.Password, made.Recovery = engine.Check, "/fixtures/one", secret.Secret{}, secret.Secret{}
	if err := os.WriteFile(made.KeyFile, []byte(password.Reveal()+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	check(t, ctx, made, egress.Internet(), engine.Complete)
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
	maker := fixture(t, engine.Create)
	switch suite {
	case "closed":
		t.Run("engine-no-isolation", func(t *testing.T) {
			check(t, ctx, backup, network, engine.Closed)
			check(t, ctx, reader, network, engine.Closed)
			check(t, ctx, maker, network, engine.Closed)
			test := engine.New([]engine.Approval{{Platform: engine.Platform(), Digest: engine.Digest}})
			for _, profile := range profiles {
				if test.Run(ctx, profile, engine.Repository{}).Code != engine.NoPID {
					t.Fatal("outside the unit, missing PID namespace not detected")
				}
			}
			t.Log(engine.NoPID)
		})
	case "crash":
		for _, profile := range profiles {
			t.Run("engine-output-is-untrusted/crash/"+string(profile), func(t *testing.T) {
				conn, err := (&net.Dialer{}).DialContext(ctx, "unix", "/run/ark-engine-"+string(profile)+".sock")
				if err != nil {
					t.Fatal(err)
				}
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
				answer, err := io.ReadAll(io.LimitReader(conn, 3))
				if err != nil || string(answer) != "ok" {
					t.Fatal("child signal or core flag check failed")
				}
				t.Log("keyctl and memfd_create SIGSYS, abort SIGABRT, no core dumps")
			})
		}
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
		t.Run("engine-other-job", func(t *testing.T) {
			otherJob(t, [2]engine.Profile{engine.Backup, engine.Check}, [2]engine.Profile{engine.Check, engine.Check}, [2]engine.Profile{engine.Backup, engine.Backup})
		})
		waitForExit(t)
	case "create":
		t.Run("engine-create", func(t *testing.T) {
			made := check(t, ctx, maker, network, engine.Complete)
			opens(t, ctx, maker, maker.Password)
			opens(t, ctx, maker, maker.Recovery)
			again := fixture(t, engine.Create)
			again.Place = maker.Place
			check(t, ctx, again, network, engine.Failed)
			opens(t, ctx, maker, maker.Recovery)
			t.Logf("repository %s with two key files, opened by each password; a second creation at its place failed", made.Repository[:8])
		})
		t.Run("engine-create-interrupted", createInterrupted)
		t.Run("engine-other-job", func(t *testing.T) {
			otherJob(t, [2]engine.Profile{engine.Create, engine.Create}, [2]engine.Profile{engine.Create, engine.Backup})
		})
		waitForExit(t)
	case "transfer":
		for _, profile := range []engine.Profile{engine.Check, engine.Backup} {
			t.Run("engine-proxy-ends/"+string(profile), func(t *testing.T) { proxyEnds(t, profile) })
			t.Run("engine-output-is-untrusted/"+string(profile), func(t *testing.T) { output(t, profile) })
		}
		t.Run("engine-output-is-untrusted/create", func(t *testing.T) {
			maker.Key.SecretAccessKey = secret.New("unusable")
			if made := check(t, ctx, maker, network, engine.Failed); made != (engine.Result{Code: engine.Failed}) {
				t.Fatal("a refused creation names a repository")
			}
			t.Log("a refused key ends the creation without a repository")
		})
		waitForExit(t)
	case "wrong":
		t.Run("engine-wrong-checksum", func(t *testing.T) {
			check(t, ctx, backup, network, engine.BadChecksum)
			check(t, ctx, reader, network, engine.BadChecksum)
			check(t, ctx, maker, network, engine.BadChecksum)
		})
	default:
		want := map[string]engine.Code{
			"PrivatePIDs": engine.NoPID, "PrivateNetwork": engine.NoNetwork, "TemporaryFileSystem": engine.NoMount,
			"SystemCallFilter": engine.NoFilter, "RestrictAddressFamilies": engine.NoFamilies,
			"PrivateDevices": engine.NoDevices, "PrivateIPC": engine.NoIPC, "RestrictNamespaces": engine.NoNamespaces,
			"User": engine.NoProfile, "CapabilityBoundingSet": engine.NoProfile,
			"LimitCORE": engine.NoCore, "setrlimit": engine.NoCore, "prlimit64": engine.NoCore,
			"InaccessiblePaths": engine.NoCore, "core_pattern": engine.NoCore,
			"open_by_handle_at": engine.NoFilter, "DynamicUser": engine.NoProfile, "netlink": engine.NoFamilies,
		}[suite]
		if want == "" {
			t.Fatal("unknown drill")
		}
		t.Run("engine-no-isolation/"+suite, func(t *testing.T) {
			check(t, ctx, backup, network, want)
			check(t, ctx, reader, network, want)
			check(t, ctx, maker, network, want)
			t.Logf("backup, check and create refused: %s", want)
		})
	}
}
