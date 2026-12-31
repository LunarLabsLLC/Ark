package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestArguments(t *testing.T) {
	common := []string{"--json", "--no-cache", "--password-file", "/proc/self/fd/3", "--cacert", "/ca.pem", "-o", "s3.bucket-lookup=path"}
	id := strings.Repeat("a", 64)
	for _, test := range []struct {
		profile Profile
		id      string
		want    []string
	}{
		{Backup, "", []string{"backup", "--one-file-system", "--", "/source"}},
		{Backup, id, []string{"snapshots", "--no-lock", id}},
		{Check, "", []string{"check", "--no-lock", "--read-data"}},
	} {
		if !slices.Equal(arguments(test.profile, test.id), slices.Concat(common, test.want)) {
			t.Fatalf("unexpected arguments for %s", test.profile)
		}
	}
	if arguments("copy", "") != nil || arguments(Create, "") != nil || arguments(Check, id) != nil || arguments(Backup, "--insecure-tls") != nil {
		t.Fatal("accepted an unknown operation or a flag as a snapshot")
	}
	t.Setenv("NO_PROXY", "*")
	t.Setenv("RESTIC_PASSWORD", "inherited")
	r := Repository{Location: "https://storage.test/drill", Proxy: netip.MustParseAddrPort("127.0.0.1:1234"), Access: "mark-a", Secret: "mark-b", Token: "mark-c", Password: "mark-d", Recovery: "mark-e", Region: "eu-1"}
	want := []string{"RESTIC_PROGRESS_FPS=0.0001", "TMPDIR=/staging", "HTTPS_PROXY=http://" + r.Proxy.String(), "RESTIC_REPOSITORY=s3:" + r.Location,
		"AWS_DEFAULT_REGION=eu-1", "AWS_ACCESS_KEY_ID=mark-a", "AWS_SECRET_ACCESS_KEY=mark-b", "AWS_SESSION_TOKEN=mark-c"}
	encoded, err := json.Marshal(r)
	if err != nil || strings.Contains(string(encoded)+fmt.Sprintf("%#v", r), "mark-") {
		t.Fatal("repository credentials printed")
	}
	if !slices.Equal(r.environment(), want) {
		t.Fatal("unexpected environment")
	}
}

func TestProgressAfterDeadline(t *testing.T) {
	t.Setenv("RESTIC_PROGRESS_FPS", "60")
	for _, value := range (Repository{}).environment() {
		if raw, ok := strings.CutPrefix(value, "RESTIC_PROGRESS_FPS="); ok {
			fps, err := strconv.ParseFloat(raw, 64)
			if err == nil && fps > 0 && fps*Limit.Seconds() < 1 {
				return
			}
		}
	}
	t.Fatal("periodic status output could fill the buffer before the job deadline")
}

func TestCreationResult(t *testing.T) {
	id := func(letter string) string { return strings.Repeat(letter, 64) }
	made := Result{Code: Complete, Repository: id("a"), Daily: id("b"), Recovery: id("c")}
	if !made.Valid(Create) || made.Valid(Check) || made.Valid(Backup) {
		t.Error("the result of a creation counts for the wrong profile")
	}
	for name, change := range map[string]func(*Result){
		"no repository":     func(r *Result) { r.Repository = "" },
		"one key file":      func(r *Result) { r.Recovery = r.Daily },
		"a short name":      func(r *Result) { r.Daily = "bbbbbbbb" },
		"a snapshot":        func(r *Result) { r.Snapshot = id("d") },
		"IDs of a failure":  func(r *Result) { r.Code = Failed },
		"a partial success": func(r *Result) { r.Code = Partial },
	} {
		wrong := made
		if change(&wrong); wrong.Valid(Create) {
			t.Errorf("accepted %s", name)
		}
	}
	for output, want := range map[string]string{
		`{"message_type":"initialized","id":"` + id("a") + `","repository":"s3:x"}`: id("a"),
		`{"message_type":"summary","id":"` + id("a") + `"}`:                         "",
		`created restic repository`:                                                 "",
	} {
		if got := initialized([]byte(output)); got != want {
			t.Errorf("%s = %q", output, got)
		}
	}
	for output, want := range map[string][2]string{
		`[{"current":false,"id":"b"},{"current":true,"id":"c"}]`:                            {"c", "b"},
		`[{"current":true,"id":"b"},{"current":false,"id":"c"}]`:                            {"b", "c"},
		`[{"current":true,"id":"b"},{"current":true,"id":"c"}]`:                             {},
		`[{"current":false,"id":"b"},{"current":false,"id":"c"}]`:                           {},
		`[{"current":true,"id":"b"}]`:                                                       {},
		`[{"current":true,"id":"b"},{"current":false,"id":"c"},{"current":false,"id":"d"}]`: {},
		`null`: {}, `saved new key`: {},
	} {
		if with, other := opened([]byte(output)); with != want[0] || other != want[1] {
			t.Errorf("%s = %q and %q", output, with, other)
		}
	}
}

func TestJobResult(t *testing.T) {
	id := strings.Repeat("a", 64)
	for _, r := range []Result{{}, {Code: "marker"}, {Code: Failed, Snapshot: "marker"}, {Code: Complete, Snapshot: "marker"}, {Code: NoUnit, Bytes: 1}, {Code: NotConnected}} {
		if r.Valid(Backup) || r.Valid(Check) || r.Valid(Create) {
			t.Error("accepted unknown code or unexpected result fields")
		}
	}
	for _, code := range []Code{Complete, Partial} {
		r := Result{Code: code, Snapshot: id, Files: 1, Bytes: 17}
		if !r.Valid(Backup) || r.Valid(Check) {
			t.Error("snapshot accepted for the wrong profile")
		}
	}
	if !(Result{Code: Complete}).Valid(Check) || !(Result{Code: Partial}).Valid(Backup) || !(Result{Code: WrongPassword}).Valid(Check) {
		t.Error("rejected valid job result")
	}
}

func TestExitCodes(t *testing.T) {
	for exit, want := range map[int]Code{0: Complete, 1: Failed, 2: RuntimeError, 3: Partial, 10: MissingRepo, 11: Locked, 12: WrongPassword, 130: Canceled, -1: Failed, 42: Failed} {
		if exitCode(Backup, exit) != want {
			t.Errorf("exit %d, want %s", exit, want)
		}
	}
	if exitCode(Check, 3) != Failed {
		t.Error("a failed check is not a partial backup")
	}
}

func TestLargeStderr(t *testing.T) {
	if os.Getenv("ARK_TEST_STDERR") == "1" {
		if _, err := os.Stderr.Write(make([]byte, 5<<20)); err != nil {
			os.Exit(1)
		}
		fmt.Printf(`{"message_type":"summary","snapshot_id":"%s","total_files_processed":1,"total_bytes_processed":17}`, strings.Repeat("c", 64))
		os.Exit(3)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestLargeStderr$")
	cmd.Env = []string{"ARK_TEST_STDERR=1"}
	out, err := capture(cmd, cancel)
	var exit *exec.ExitError
	if ctx.Err() != nil || !errors.As(err, &exit) || exit.ExitCode() != 3 {
		t.Fatalf("large stderr interrupted the child: %v", err)
	}
	if got := result(Backup, exit.ExitCode(), out); got.Code != Partial || got.Bytes != 17 {
		t.Fatal("lost partial backup summary")
	}
}

func TestEngine(t *testing.T) {
	t.Run("engine-no-isolation", func(t *testing.T) {
		if New(Release()).Ready(Backup) != Closed || New([]Approval{{Platform: Platform(), Digest: "unknown"}}).Ready(Check) != Closed {
			t.Fatal("unapproved release started")
		}
		if code := New([]Approval{{Platform: Platform(), Digest: Digest}}).Ready(Backup); code != NoPID {
			t.Fatalf("ordinary process: %s", code)
		}
	})
	t.Run("engine-output-is-untrusted", func(t *testing.T) {
		id := strings.Repeat("c", 64)
		summary := fmt.Sprintf(`{"message_type":"summary","snapshot_id":"%s","total_files_processed":2,"total_bytes_processed":17,"name":"marker"}`, id)
		valid := []byte("{\"message_type\":\"status\",\"current_files\":[\"marker\"]}\n" + summary)
		got := result(Backup, 0, valid)
		if got != (Result{Code: Complete, Snapshot: id, Files: 2, Bytes: 17}) || result(Backup, 3, valid).Code != Partial {
			t.Fatal("wrong backup summary")
		}
		if result(Backup, 12, valid).Code != WrongPassword || result(Check, 0, []byte(`{"message_type":"summary","num_errors":0}`)).Code != Complete {
			t.Fatal("the exit code or named fields were ignored")
		}
		for _, raw := range []string{"", "marker", summary + summary, summary + "marker", strings.Replace(summary, id, "marker", 1),
			strings.Replace(summary, ":17", ":-1", 1), `{"message_type":"summary","num_errors":1}`, `{"message_type":"error","error":"marker"}`} {
			for _, profile := range []Profile{Check, Backup} {
				seen := result(profile, 0, []byte(raw))
				safe, err := json.Marshal(seen)
				if err != nil || strings.Contains(string(safe), "marker") || seen.Code == Complete {
					t.Fatal("untrusted output accepted")
				}
			}
		}
		if !found([]byte(`[{"id":"`+id+`"}]`), id) || found([]byte("[]"), id) || found([]byte(`[{"id":"other"}]`), id) {
			t.Fatal("snapshot lookup did not require the exact ID")
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		b := bounded{cancel: cancel}
		if _, err := b.Write(make([]byte, 4<<20+1)); err == nil || ctx.Err() == nil {
			t.Fatal("output limit did not cancel the job")
		}
	})
}
