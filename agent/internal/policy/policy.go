package policy

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"github.com/LunarLabsLLC/Ark/packages/contracts/agentapi"
)

const (
	Path    = "/etc/ark/agent.toml"
	Root    = 0
	largest = 64 << 10
)

var (
	setting = regexp.MustCompile(`^allowed_orders\s*=\s*\[(.*)\]$`)
	entry   = regexp.MustCompile(`^"([a-z.]+)"$`)
)

func Read(path string, owner uint32) agentapi.Policy {
	allowed, problem := read(path, owner)
	if problem != "" || allowed == nil {
		allowed = []string{}
	}
	return agentapi.Policy{Problem: problem, AllowedOrders: allowed}
}

func read(path string, owner uint32) (allowed []string, problem string) {
	folder, err := os.Stat(filepath.Dir(path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, agentapi.PolicyMissing
	}
	if err != nil || !onlyFor(folder, owner) {
		return nil, agentapi.PolicyOpen
	}
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, agentapi.PolicyMissing
	}
	if err != nil {
		return nil, agentapi.PolicyInvalid
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || !onlyFor(info, owner) {
		return nil, agentapi.PolicyOpen
	}
	raw, err := io.ReadAll(io.LimitReader(file, largest+1))
	if err != nil || len(raw) > largest {
		return nil, agentapi.PolicyInvalid
	}
	return parse(string(raw))
}

func onlyFor(info fs.FileInfo, owner uint32) bool {
	held, known := info.Sys().(*syscall.Stat_t)
	return known && held.Uid == owner && info.Mode().Perm()&0o022 == 0
}

func parse(text string) (allowed []string, problem string) {
	found := false
	for line := range strings.Lines(text) {
		line, _, _ = strings.Cut(line, "#")
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		match := setting.FindStringSubmatch(line)
		if match == nil || found {
			return nil, agentapi.PolicyInvalid
		}
		found = true
		list := strings.TrimSuffix(strings.TrimSpace(match[1]), ",")
		if strings.TrimSpace(list) == "" {
			continue
		}
		for item := range strings.SplitSeq(list, ",") {
			kind := entry.FindStringSubmatch(strings.TrimSpace(item))
			if kind == nil || !slices.Contains(agentapi.OrderKinds, kind[1]) {
				return nil, agentapi.PolicyInvalid
			}
			allowed = append(allowed, kind[1])
		}
	}
	return allowed, ""
}
