package repositories

import (
	"fmt"
	"slices"
	"testing"

	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3"
)

func TestCompare(t *testing.T) {
	name := func(number int) string { return fmt.Sprintf("%064x", number) }
	made := []string{name(1), name(2)}
	many := slices.Clone(made)
	for number := range mostNamed + 1 {
		many = append(many, name(number+3))
	}
	for what, c := range map[string]struct {
		names            []string
		all              bool
		unknown, missing []string
	}{
		"both and nothing else":           {[]string{name(2), name(1)}, true, nil, nil},
		"one that Ark did not make":       {[]string{name(1), name(3), name(2)}, true, []string{name(3)}, nil},
		"one of Ark is gone":              {[]string{name(1)}, true, nil, []string{name(2)}},
		"nothing is there":                {nil, true, nil, made},
		"names that are no key file":      {[]string{name(1), name(2), "<script>", "a/b", name(3) + "0"}, true, []string{s3.Other}, nil},
		"more than fit in an answer":      {[]string{name(1), name(4)}, false, []string{name(4), s3.Other}, nil},
		"more unknown ones than are kept": {many, true, append(slices.Clone(many[2:2+mostNamed]), s3.Other), nil},
	} {
		got := compare(c.names, c.all, made)
		if !slices.Equal(got.unknown, c.unknown) || !slices.Equal(got.missing, c.missing) {
			t.Errorf("%s: unknown %q and missing %q, want %q and %q", what, got.unknown, got.missing, c.unknown, c.missing)
		}
		if got.unknown == nil || got.missing == nil {
			t.Errorf("%s: an empty list is null", what)
		}
	}
}
