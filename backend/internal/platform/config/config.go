package config

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
)

const (
	configFile    = "ARK_CONFIG_FILE"
	migrationURL  = "ARK_MIGRATION_DATABASE_URL_FILE"
	agentCAKey    = "ARK_AGENT_CA_KEY_FILE"
	largestSecret = 16 << 10
)

const shortestKey = 32

const SecretKeySource = "file"

var Settings = []string{
	"ARK_AGENT_ADDR", "ARK_AGENT_CA_KEY_FILE", "ARK_AGENT_URL", configFile, "ARK_DATABASE_URL_FILE", "ARK_DATA_DIR", "ARK_HTTP_ADDR", "ARK_METRICS_ADDR", migrationURL, "ARK_PRIVATE_TARGETS",
	"ARK_PUBLIC_URL", "ARK_SECRET_KEY_FILE", "ARK_SETUP_SECRET_FILE", "ARK_TRUSTED_PROXIES",
}

type Config struct {
	HTTPAddr       string
	MetricsAddr    string
	TrustedProxies []netip.Prefix
	DatabaseURL    secret.Secret
	DataDir        string
	PublicURL      *url.URL
	SecretKey      secret.Secret
	SetupSecret    secret.Secret
	PrivateTargets []string
	AgentAddr      string
	AgentURL       *url.URL
	AgentCAKey     secret.Secret
}

type Migration struct {
	DatabaseURL    secret.Secret
	ApplicationURL secret.Secret
}

func Load(lookup func(string) (string, bool)) (Config, error) {
	l := newLoader(lookup)
	c := Config{
		HTTPAddr:       l.address("ARK_HTTP_ADDR", "127.0.0.1:8080"),
		MetricsAddr:    l.address("ARK_METRICS_ADDR", "127.0.0.1:9090"),
		TrustedProxies: l.prefixes("ARK_TRUSTED_PROXIES"),
		DatabaseURL:    l.secret("ARK_DATABASE_URL_FILE"),
		DataDir:        l.str("ARK_DATA_DIR", ""),
		PublicURL:      l.publicURL("ARK_PUBLIC_URL"),
		SecretKey:      l.key("ARK_SECRET_KEY_FILE"),
		PrivateTargets: l.targets("ARK_PRIVATE_TARGETS"),
		AgentAddr:      l.address("ARK_AGENT_ADDR", "127.0.0.1:8443"),
	}
	key, address := l.str(agentCAKey, ""), l.str("ARK_AGENT_URL", "")
	switch {
	case key != "" && address != "":
		c.AgentCAKey, c.AgentURL = l.secret(agentCAKey), l.publicURL("ARK_AGENT_URL")
	case key != "" || address != "":
		l.fail(agentCAKey, "and ARK_AGENT_URL belong together; set both or none")
	}
	if l.str("ARK_SETUP_SECRET_FILE", "") != "" {
		c.SetupSecret = l.key("ARK_SETUP_SECRET_FILE")
	}
	if !filepath.IsAbs(c.DataDir) {
		l.fail("ARK_DATA_DIR", "is required and must be an absolute directory path")
	}
	return c, errors.Join(l.errs...)
}

func LoadMigration(lookup func(string) (string, bool)) (Migration, error) {
	l := newLoader(lookup)
	m := Migration{DatabaseURL: l.secret(migrationURL), ApplicationURL: l.secret("ARK_DATABASE_URL_FILE")}
	return m, errors.Join(l.errs...)
}

func LoadAuthority(lookup func(string) (string, bool)) (path string, err error) {
	l := newLoader(lookup)
	if path = l.str(agentCAKey, ""); !filepath.IsAbs(path) {
		l.fail(agentCAKey, "is required and must be the absolute path of a file that does not exist yet")
	}
	return path, errors.Join(l.errs...)
}

func LoadOperator(lookup func(string) (string, bool)) (secret.Secret, error) {
	l := newLoader(lookup)
	url := l.secret(migrationURL)
	return url, errors.Join(l.errs...)
}

func newLoader(lookup func(string) (string, bool)) *loader {
	l := &loader{lookup: lookup}
	if path, _ := l.environment(configFile); path != "" {
		l.file = l.settings(path)
	}
	for _, name := range slices.Sorted(maps.Keys(l.file)) {
		if name == configFile || !slices.Contains(Settings, name) {
			l.fail(configFile, "has "+name+", which is not a setting")
		}
	}
	return l
}

type loader struct {
	lookup func(string) (string, bool)
	file   map[string]string
	errs   []error
}

func (l *loader) fail(name, reason string) {
	l.errs = append(l.errs, fmt.Errorf("%s %s", name, reason))
}

var settingLine = regexp.MustCompile(`^(ARK_[A-Z_]+)\s*=(.*)$`)

func (l *loader) settings(path string) map[string]string {
	raw, err := os.ReadFile(path)
	if err != nil {
		l.fail(configFile, "cannot be read: "+fault.Describe(err))
		return nil
	}
	found := map[string]string{}
	number := 0
	for line := range strings.Lines(string(raw)) {
		number++
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		match := settingLine.FindStringSubmatch(line)
		if match == nil {
			l.fail(configFile, fmt.Sprintf("line %d is not ARK_NAME=value", number))
			continue
		}
		if _, twice := found[match[1]]; twice {
			l.fail(configFile, "has "+match[1]+" twice")
		}
		found[match[1]] = match[2]
	}
	return found
}

func (l *loader) environment(name string) (value string, set bool) {
	if !slices.Contains(Settings, name) {
		l.fail(name, "is not a declared setting")
		return "", true
	}
	return l.lookup(name)
}

func (l *loader) str(name, fallback string) string {
	value, set := l.environment(name)
	if !set {
		value = l.file[name]
	}
	return cmp.Or(strings.TrimSpace(value), fallback)
}

func (l *loader) secret(name string) secret.Secret {
	path := l.str(name, "")
	if path == "" {
		l.fail(name, "is required and must be the path of a file with the value")
		return secret.Secret{}
	}
	value, refusal := readSecret(path)
	if refusal != "" {
		l.fail(name, refusal)
	}
	return secret.New(value)
}

func (l *loader) key(name string) secret.Secret {
	key := l.secret(name)
	if n := len(key.Reveal()); n > 0 && n < shortestKey {
		l.fail(name, fmt.Sprintf("must name a file with at least %d characters", shortestKey))
	}
	return key
}

func (l *loader) publicURL(name string) *url.URL {
	address, err := url.Parse(l.str(name, ""))
	if err != nil || address.Scheme != "https" || address.Hostname() == "" || address.User != nil ||
		strings.Trim(address.Path, "/") != "" || address.RawQuery != "" || address.Fragment != "" {
		l.fail(name, "is required and must be an https address without a path, such as https://ark.example.com")
		return nil
	}
	return &url.URL{Scheme: "https", Host: strings.TrimSuffix(strings.ToLower(address.Host), ":443")}
}

func (l *loader) targets(name string) []string {
	var out []string
	number := 0
	for item := range strings.SplitSeq(l.str(name, ""), ",") {
		number++
		if item = strings.ToLower(strings.TrimSpace(item)); item == "" {
			continue
		}
		host, port, err := net.SplitHostPort(item)
		if _, bad := strconv.ParseUint(port, 10, 16); err != nil || bad != nil || host == "" {
			l.fail(name, fmt.Sprintf("entry %d is not a host and port such as storage.example.com:9000", number))
			continue
		}
		out = append(out, item)
	}
	return out
}

func SecretFile(path string) (secret.Secret, bool) {
	value, refusal := readSecret(path)
	return secret.New(value), refusal == ""
}

func readSecret(path string) (value, refusal string) {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", "cannot be read: " + fault.Describe(err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", "cannot be read: " + fault.Describe(err)
	}
	owner, known := info.Sys().(*syscall.Stat_t)
	if !known || !info.Mode().IsRegular() {
		return "", "must name a regular file"
	}
	groups, err := os.Getgroups()
	if err != nil {
		return "", "cannot be checked: " + fault.Describe(err)
	}
	if refusal := tooOpen(info.Mode(), int(owner.Gid), append(groups, os.Getegid())); refusal != "" {
		return "", refusal
	}
	raw, err := io.ReadAll(io.LimitReader(file, largestSecret+1))
	if err != nil {
		return "", "cannot be read: " + fault.Describe(err)
	}
	if len(raw) > largestSecret {
		return "", fmt.Sprintf("names a file that is larger than %d bytes", largestSecret)
	}
	if value = strings.TrimSpace(string(raw)); value == "" {
		return "", "names an empty file"
	}
	return value, ""
}

func tooOpen(mode fs.FileMode, group int, ours []int) string {
	if mode.Perm()&0o037 != 0 {
		return "names a file that its group can change or that every user of this machine can open; run chmod 600 on it"
	}
	if mode.Perm()&0o040 != 0 && !slices.Contains(ours, group) {
		return "names a file that a group can read to which Ark does not belong; run chmod 600 on it"
	}
	return ""
}

func (l *loader) address(name, fallback string) string {
	value := l.str(name, fallback)
	_, port, err := net.SplitHostPort(value)
	if err == nil {
		_, err = strconv.ParseUint(port, 10, 16)
	}
	if err != nil {
		l.fail(name, "must be an address and port such as "+fallback)
	}
	return value
}

func (l *loader) prefixes(name string) []netip.Prefix {
	var out []netip.Prefix
	number := 0
	for item := range strings.SplitSeq(l.str(name, ""), ",") {
		number++
		if item = strings.TrimSpace(item); item == "" {
			continue
		}
		if addr, err := netip.ParseAddr(item); err == nil {
			out = append(out, netip.PrefixFrom(addr, addr.BitLen()))
			continue
		}
		prefix, err := netip.ParsePrefix(item)
		if err != nil {
			l.fail(name, fmt.Sprintf("entry %d is not an IP address or CIDR range", number))
			continue
		}
		out = append(out, prefix.Masked())
	}
	return out
}
