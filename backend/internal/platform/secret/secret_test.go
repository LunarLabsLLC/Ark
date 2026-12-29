package secret_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
)

type hidden struct {
	Shown  secret.Secret
	nested secret.Secret
}

func TestSecretsNeverPrint(t *testing.T) {
	const marked = "hunter2"
	s := secret.New(marked)
	holder := hidden{Shown: s, nested: s}
	var out bytes.Buffer
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
		fmt.Fprintf(&out, verb+"\n", s)
		fmt.Fprintf(&out, verb+"\n", holder)
		fmt.Fprintf(&out, verb+"\n", &holder)
	}
	for _, handler := range []slog.Handler{slog.NewJSONHandler(&out, nil), slog.NewTextHandler(&out, nil)} {
		slog.New(handler).Info("start", "secret", s, "holder", holder, "error", fmt.Errorf("refused %v: %w", s, errors.New("closed")))
	}
	if err := json.NewEncoder(&out).Encode(map[string]any{"secret": s, "holder": holder}); err != nil {
		t.Fatal(err)
	}
	for _, leaked := range []string{marked, fmt.Sprintf("%x", marked)} {
		if strings.Contains(out.String(), leaked) {
			t.Errorf("%q is printed:\n%s", leaked, out.String())
		}
	}
	if s.Reveal() != marked || (secret.Secret{}).Reveal() != "" {
		t.Error("Reveal does not return the value")
	}
}
