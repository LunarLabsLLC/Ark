package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	databaseURL = "postgres://ark:hunter2@db/ark"
	longSecret  = "hunter2-hunter2-hunter2-hunter2-hunter2"
)

func write(t *testing.T, content string, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	return path
}

func env(t *testing.T, overrides map[string]string) func(string) (string, bool) {
	t.Helper()
	values := map[string]string{
		"ARK_DATABASE_URL_FILE": write(t, databaseURL+"\n", 0o600), "ARK_DATA_DIR": "/data",
		"ARK_PUBLIC_URL": "https://ark.example.com", "ARK_SECRET_KEY_FILE": write(t, longSecret+"\n", 0o600),
	}
	for name, value := range overrides {
		values[name] = value
	}
	return func(name string) (string, bool) {
		v, ok := values[name]
		return v, ok
	}
}

func TestLoadNeedsOnlyWhatArkCannotGuess(t *testing.T) {
	c, err := Load(env(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.DatabaseURL.Reveal() != databaseURL || c.DataDir != "/data" || c.SecretKey.Reveal() != longSecret || c.PublicURL.String() != "https://ark.example.com" {
		t.Errorf("config = %+v", c)
	}
	if c.HTTPAddr != "127.0.0.1:8080" || c.MetricsAddr != "127.0.0.1:9090" {
		t.Errorf("without a setting the server listens on %s and %s, want loopback", c.HTTPAddr, c.MetricsAddr)
	}
	if c.SetupSecret.Reveal() != "" || len(c.PrivateTargets) != 0 {
		t.Errorf("without a setting there is a setup secret or a private target: %v", c.PrivateTargets)
	}
}

func TestPublicURL(t *testing.T) {
	for address, want := range map[string]string{
		"https://Ark.Example.com/": "https://ark.example.com", "https://ark.example.com:443": "https://ark.example.com",
		"https://ark.example.com:8443": "https://ark.example.com:8443",
		"":                             "", "http://ark.example.com": "", "ark.example.com": "", "https://": "", "https://a:hunter2@ark.example.com": "",
		"https://ark.example.com/ark": "", "https://ark.example.com?a=hunter2": "", "https://ark.example.com#a": "",
	} {
		c, err := Load(env(t, map[string]string{"ARK_PUBLIC_URL": address}))
		if want == "" {
			if err == nil || !strings.Contains(err.Error(), "ARK_PUBLIC_URL is required and must be an https address") || strings.Contains(err.Error(), "hunter2") {
				t.Errorf("%q: error = %v", address, err)
			}
			continue
		}
		if err != nil || c.PublicURL.String() != want {
			t.Errorf("%q is read as %v, %v, want %s", address, c.PublicURL, err, want)
		}
	}
}

func TestPrivateTargets(t *testing.T) {
	c, err := Load(env(t, map[string]string{"ARK_PRIVATE_TARGETS": "Storage.internal:9000, [fd12::1]:443,"}))
	if err != nil || !slices.Equal(c.PrivateTargets, []string{"storage.internal:9000", "[fd12::1]:443"}) {
		t.Errorf("targets = %v, %v", c.PrivateTargets, err)
	}
}

func TestMigrationKeepsItsOwnDatabaseUser(t *testing.T) {
	const owner = "postgres://owner:hunter2@db/ark"
	m, err := LoadMigration(env(t, map[string]string{migrationURL: write(t, owner, 0o600)}))
	if err != nil || m.DatabaseURL.Reveal() != owner || m.ApplicationURL.Reveal() != databaseURL {
		t.Errorf("migration = %+v, %v", m, err)
	}
	if _, err := LoadMigration(env(t, nil)); err == nil || !strings.Contains(err.Error(), migrationURL+" is required") {
		t.Errorf("without %s: %v", migrationURL, err)
	}
}

func TestTheOperatorNeedsOnlyTheUserOfTheMigrations(t *testing.T) {
	const owner = "postgres://owner:hunter2@db/ark"
	only := map[string]string{migrationURL: write(t, owner, 0o600)}
	url, err := LoadOperator(func(name string) (string, bool) { return only[name], only[name] != "" })
	if err != nil || url.Reveal() != owner {
		t.Errorf("the user of the operator = %s, %v", url.Reveal(), err)
	}
	if _, err := LoadOperator(env(t, nil)); err == nil || !strings.Contains(err.Error(), migrationURL+" is required") {
		t.Errorf("without %s: %v", migrationURL, err)
	}
}

func TestEnvironmentWinsOverTheFile(t *testing.T) {
	file := write(t, "# listeners\n\nARK_HTTP_ADDR = :1000\nARK_METRICS_ADDR=:2000\nARK_TRUSTED_PROXIES=10.0.0.9/8, 192.0.2.1\n", 0o644)
	c, err := Load(env(t, map[string]string{"ARK_CONFIG_FILE": file, "ARK_METRICS_ADDR": ":3000"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.HTTPAddr != ":1000" || c.MetricsAddr != ":3000" {
		t.Errorf("addresses = %s %s", c.HTTPAddr, c.MetricsAddr)
	}
	if len(c.TrustedProxies) != 2 || c.TrustedProxies[0].String() != "10.0.0.0/8" || c.TrustedProxies[1].String() != "192.0.2.1/32" {
		t.Errorf("proxies = %v", c.TrustedProxies)
	}
	c, err = Load(env(t, map[string]string{"ARK_CONFIG_FILE": file, "ARK_HTTP_ADDR": "", "ARK_TRUSTED_PROXIES": ""}))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.TrustedProxies) != 0 || c.HTTPAddr != "127.0.0.1:8080" {
		t.Errorf("empty variables leave the proxies %v and the address %s of the file in place", c.TrustedProxies, c.HTTPAddr)
	}
}

func TestOnlyDeclaredSettingsAreRead(t *testing.T) {
	l := &loader{lookup: func(string) (string, bool) { return "on", true }}
	if value := l.str("ARK_DEBUG", ""); value != "" || len(l.errs) != 1 || !strings.Contains(l.errs[0].Error(), "ARK_DEBUG is not a declared setting") {
		t.Errorf("an undeclared setting gives %q and %v", value, l.errs)
	}
}

func TestLoadReportsEveryProblemWithoutValues(t *testing.T) {
	for name, tc := range map[string]struct {
		env  map[string]string
		want []string
	}{
		"nothing set": {
			map[string]string{"ARK_DATABASE_URL_FILE": "", "ARK_DATA_DIR": "", "ARK_PUBLIC_URL": "", "ARK_SECRET_KEY_FILE": ""},
			[]string{"ARK_DATABASE_URL_FILE is required", "ARK_DATA_DIR is required", "ARK_PUBLIC_URL is required", "ARK_SECRET_KEY_FILE is required"},
		},
		"wrong values": {
			map[string]string{"ARK_DATA_DIR": "hunter2", "ARK_HTTP_ADDR": "hunter2", "ARK_METRICS_ADDR": "localhost:hunter2", "ARK_TRUSTED_PROXIES": "10.0.0.0/8, hunter2", "ARK_PRIVATE_TARGETS": "a:1,hunter2,b:hunter2"},
			[]string{"ARK_DATA_DIR", "ARK_HTTP_ADDR", "ARK_METRICS_ADDR", "ARK_TRUSTED_PROXIES entry 2", "ARK_PRIVATE_TARGETS entry 2", "ARK_PRIVATE_TARGETS entry 3"},
		},
		"short keys": {
			map[string]string{"ARK_SECRET_KEY_FILE": write(t, "hunter2", 0o600), "ARK_SETUP_SECRET_FILE": write(t, "hunter2", 0o600)},
			[]string{"ARK_SECRET_KEY_FILE must name a file with at least 32", "ARK_SETUP_SECRET_FILE must name a file with at least 32"},
		},
		"connection string instead of a path": {map[string]string{"ARK_DATABASE_URL_FILE": databaseURL}, []string{"ARK_DATABASE_URL_FILE cannot be read: no such file"}},
		"missing config file":                 {map[string]string{"ARK_CONFIG_FILE": "/nothing/hunter2"}, []string{"ARK_CONFIG_FILE cannot be read: no such file"}},
		"empty secret":                        {map[string]string{"ARK_DATABASE_URL_FILE": write(t, "\n", 0o600)}, []string{"ARK_DATABASE_URL_FILE names an empty file"}},
		"config file": {
			map[string]string{"ARK_CONFIG_FILE": write(t, databaseURL+"?a=b\nARK_DATABASE_URL="+databaseURL+"\nARK_HTTP_ADDR=:1\nARK_HTTP_ADDR=:2\nARK_CONFIG_FILE=x\n", 0o600)},
			[]string{"line 1 is not ARK_NAME=value", "has ARK_DATABASE_URL, which is not a setting", "has ARK_HTTP_ADDR twice", "has ARK_CONFIG_FILE, which is not a setting"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Load(env(t, tc.env))
			if err == nil {
				t.Fatal("expected an error")
			}
			for _, want := range tc.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error does not say %q:\n%v", want, err)
				}
			}
			if strings.Contains(err.Error(), "hunter2") {
				t.Errorf("the error shows a value:\n%v", err)
			}
		})
	}
}

func TestSecretFileModes(t *testing.T) {
	for mode, refused := range map[os.FileMode]bool{
		0o400: false, 0o600: false, 0o440: false, 0o640: false,
		0o610: true, 0o620: true, 0o660: true, 0o601: true, 0o602: true, 0o604: true, 0o644: true,
	} {
		path := write(t, databaseURL, 0o600)
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(env(t, map[string]string{"ARK_DATABASE_URL_FILE": path})); (err != nil) != refused {
			t.Errorf("mode %o: %v", mode, err)
		}
	}
}

func TestGroupsThatMayReadASecret(t *testing.T) {
	ours := []int{1000, 2000}
	for _, tc := range []struct {
		mode    os.FileMode
		group   int
		refused bool
	}{{0o440, 2000, false}, {0o440, 3000, true}, {0o400, 3000, false}, {0o460, 2000, true}} {
		if refusal := tooOpen(tc.mode, tc.group, ours); (refusal != "") != tc.refused {
			t.Errorf("mode %o of group %d read by a member of %v: %q", tc.mode, tc.group, ours, refusal)
		}
	}
}

func TestSecretMustBeASmallRegularFile(t *testing.T) {
	pipe := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	if err := os.Chmod(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		pipe: "regular file", directory: "regular file", os.DevNull: "regular file",
		write(t, strings.Repeat("x", 1<<20), 0o600): "larger than",
	} {
		result := make(chan error, 1)
		go func() {
			_, err := Load(env(t, map[string]string{"ARK_DATABASE_URL_FILE": path}))
			result <- err
		}()
		select {
		case err := <-result:
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s: error = %v, want %q", path, err, want)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("%s: still waiting for the file", path)
		}
	}
}

func TestSecretFileReplacedDuringRotation(t *testing.T) {
	directory := t.TempDir()
	safe, planted := filepath.Join(directory, "safe"), filepath.Join(directory, "planted")
	current, next := filepath.Join(directory, "current"), filepath.Join(directory, "next")
	for path, mode := range map[string]os.FileMode{safe: 0o600, planted: 0o644} {
		if err := os.WriteFile(path, []byte(filepath.Base(path)), mode); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(safe, current); err != nil {
		t.Fatal(err)
	}
	stop, stopped := make(chan struct{}), make(chan error, 1)
	go func() {
		for i := 0; ; i++ {
			select {
			case <-stop:
				stopped <- nil
				return
			default:
			}
			if err := os.Symlink([]string{planted, safe}[i%2], next); err != nil {
				stopped <- err
				return
			}
			if err := os.Rename(next, current); err != nil {
				stopped <- err
				return
			}
		}
	}()
	lookup := env(t, map[string]string{"ARK_DATABASE_URL_FILE": current})
	outcomes := map[string]int{}
	for range 20_000 {
		c, err := Load(lookup)
		if err != nil {
			outcomes["refused"]++
			continue
		}
		outcomes[c.DatabaseURL.Reveal()]++
	}
	close(stop)
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
	if outcomes["planted"] > 0 || outcomes["safe"] == 0 || outcomes["refused"] == 0 {
		t.Errorf("a file that everyone can read was swapped in during the check: %v", outcomes)
	}
}
