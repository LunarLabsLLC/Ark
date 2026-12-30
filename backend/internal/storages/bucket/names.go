package bucket

import (
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
)

var (
	hostPattern     = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$`)
	providerPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
	bucketPattern   = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
	prefixPattern   = regexp.MustCompile(`^([A-Za-z0-9_-][A-Za-z0-9._-]*/)*$`)
	regionPattern   = regexp.MustCompile(`^[a-z0-9-]{1,50}$`)
	aliasEndings    = []string{"-s3alias", "--ol-s3", "--x-s3", "--table-s3"}
)

const (
	longestHost     = 253
	longestProvider = 63
	longestPrefix   = 512
)

func Address(typed string) (address string, usable bool) {
	at, err := url.Parse(strings.TrimSpace(typed))
	if err != nil || !strings.EqualFold(at.Scheme, "https") || at.User != nil || strings.Trim(at.Path, "/") != "" || at.RawQuery != "" || at.ForceQuery || at.Fragment != "" {
		return "", false
	}
	host, port := strings.ToLower(at.Hostname()), at.Port()
	if len(host) > longestHost || !hostPattern.MatchString(host) || strings.HasSuffix(at.Host, ":") {
		return "", false
	}
	if number, err := strconv.ParseUint(port, 10, 16); port != "" && (err != nil || number == 0) {
		return "", false
	} else if port != "" && number != 443 {
		host += ":" + strconv.FormatUint(number, 10)
	}
	return "https://" + host, true
}

func Provider(name string) bool {
	return len(name) <= longestProvider && providerPattern.MatchString(name) && slices.Contains(Kinds, KindOf(name))
}

func KindOf(provider string) string {
	kind, _, _ := strings.Cut(provider, "-")
	return kind
}

func Name(name string) bool { return bucketPattern.MatchString(name) }

func Alias(name string) bool {
	return slices.ContainsFunc(aliasEndings, func(ending string) bool { return strings.HasSuffix(name, ending) })
}

type Place struct {
	Provider string
	Address  string
	Bucket   string
	Prefix   string
}

func (p *Place) Check(fields *validate.Fields) {
	if !Provider(p.Provider) {
		fields.Add("provider", "must begin with one of "+strings.Join(Kinds, ", ")+", alone or with a hyphen and a name of its own such as "+Kinds[0]+"-home")
	}
	p.CheckAddress(fields)
	if !Name(p.Bucket) {
		fields.Add("bucket", "must have 3 to 63 lowercase letters, digits, dots and hyphens")
	}
	if len(p.Prefix) > longestPrefix || !prefixPattern.MatchString(p.Prefix) {
		fields.Add("prefix", "must be empty or end with /, and have letters, digits, dots, underscores and hyphens between the slashes")
	}
}

func (p *Place) CheckAddress(fields *validate.Fields) {
	address, usable := Address(p.Address)
	if !usable {
		fields.Add("address", "must be an https address with a host name and without a path, such as https://s3.example.com")
	}
	p.Address = address
}

func CheckRegion(fields *validate.Fields, region string) {
	if !regionPattern.MatchString(region) {
		fields.Add("region", "must have 1 to 50 lowercase letters, digits and hyphens, such as us-east-1")
	}
}
