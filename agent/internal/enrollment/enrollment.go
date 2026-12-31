package enrollment

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"

	"github.com/LunarLabsLLC/Ark/agent/internal/disk"
	"github.com/LunarLabsLLC/Ark/agent/internal/identity"
	"github.com/LunarLabsLLC/Ark/agent/internal/link"
	"github.com/LunarLabsLLC/Ark/agent/internal/queue"
	"github.com/LunarLabsLLC/Ark/packages/contracts/agentapi"
)

const longestToken = 4 << 10

var errUsage = errors.New("use: ark-agent enroll <address> [--token-file <path>]; the token is never an argument, because every user of this machine can read those")

func Command(ctx context.Context, folder string, given []string, out io.Writer) error {
	var typed, path string
	switch {
	case len(given) == 1:
		typed = given[0]
	case len(given) == 3 && given[1] == "--token-file":
		typed, path = given[0], given[2]
	default:
		return errUsage
	}
	if agentapi.LooksLikeToken(typed) || agentapi.LooksLikeToken(path) {
		return errors.New("a token was given as an argument, where every user of this machine can read it; make a new one in Ark and type it at the prompt")
	}
	address, err := link.ReadAddress(typed)
	if err != nil {
		return err
	}
	text, err := readToken(ctx, path, out)
	if err != nil {
		return err
	}
	token, err := agentapi.ReadToken(text)
	if err != nil {
		return err
	}
	if err := BecomeOwner(folder); err != nil {
		return err
	}
	pin, err := Enroll(ctx, folder, address, token)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "This machine has enrolled and waits. Fingerprint:\n\n  %s\n\nType it into Ark at this machine, then run: systemctl enable --now ark-agent\n", pin)
	return err
}

func readToken(ctx context.Context, path string, out io.Writer) (string, error) {
	if path == "" {
		return prompt(ctx, os.Stdin, out)
	}
	file, err := os.Open(path)
	if err != nil {
		return "", errors.New("the file with the token cannot be opened")
	}
	defer file.Close()
	return firstLine(file)
}

func firstLine(from io.Reader) (string, error) {
	var line strings.Builder
	one := make([]byte, 1)
	for line.Len() < longestToken {
		n, err := from.Read(one)
		if n == 1 && one[0] != '\n' {
			line.WriteByte(one[0])
		}
		if n == 1 && one[0] == '\n' || errors.Is(err, io.EOF) {
			return line.String(), nil
		}
		if err != nil {
			return "", errors.New("the token cannot be read")
		}
	}
	return "", errors.New("this is not a token of Ark, copy all of it")
}

func BecomeOwner(folder string) error {
	info, err := os.Stat(folder)
	if err != nil {
		return fmt.Errorf("the folder %s is missing; run systemd-sysusers and systemd-tmpfiles --create first", folder)
	}
	owner, known := info.Sys().(*syscall.Stat_t)
	if !known || info.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("the folder %s can be opened by others; run chmod 700 on it", folder)
	}
	if os.Geteuid() == int(owner.Uid) {
		return nil
	}
	if os.Geteuid() != 0 {
		return errors.New("run this as root")
	}
	uid, gid := int(owner.Uid), int(owner.Gid)
	return errors.Join(syscall.Setgroups([]int{gid}), syscall.Setgid(gid), syscall.Setuid(uid))
}

func Enroll(ctx context.Context, folder, address string, token agentapi.Token) (pin agentapi.Pin, err error) {
	lock, err := disk.Lock(folder)
	if err != nil {
		return pin, err
	}
	defer lock.Close()
	held, err := identity.New(address, token.Authority, token.Agent)
	if err != nil {
		return pin, err
	}
	request, err := held.Request()
	if err != nil {
		return pin, err
	}
	client, err := link.New(address, token.Authority, nil)
	if err != nil {
		return pin, err
	}
	first := agentapi.Random()
	answer, err := client.Enroll(ctx, agentapi.Enrollment{Agent: token.Agent, Token: token.Secret, CertificateRequest: request, Connection: first})
	if refusal, known := errors.AsType[*link.Refusal](err); known {
		return pin, fmt.Errorf("%w: %s", refusal, refusal.Detail)
	}
	if err != nil {
		return pin, fmt.Errorf("there was no answer that can be used, so the token may be used up; make a new one if the next try is refused: %w", err)
	}
	held.Certificate = answer.Certificate
	if _, err := held.TLS(); err != nil {
		return pin, err
	}
	if err := errors.Join(queue.Follow(folder, answer.LastOrder, answer.LastReport), identity.Begin(folder, first)); err != nil {
		return pin, fmt.Errorf("the identity cannot be stored: %w", err)
	}
	if err := held.Save(folder); err != nil {
		return pin, fmt.Errorf("the identity cannot be stored: %w", err)
	}
	return held.Fingerprint()
}
