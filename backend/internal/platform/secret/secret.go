package secret

import (
	"fmt"
	"io"
)

const redacted = "[redacted]"

type Secret struct {
	value *string
}

func New(value string) Secret {
	return Secret{value: &value}
}

func (s Secret) Reveal() string {
	if s.value == nil {
		return ""
	}
	return *s.value
}

func (Secret) Format(state fmt.State, _ rune) {
	_, _ = io.WriteString(state, redacted)
}

func (Secret) MarshalText() ([]byte, error) {
	return []byte(redacted), nil
}

func (s *Secret) UnmarshalText(text []byte) error {
	*s = New(string(text))
	return nil
}
