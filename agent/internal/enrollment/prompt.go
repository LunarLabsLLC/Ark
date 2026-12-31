package enrollment

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

func prompt(ctx context.Context, terminal *os.File, out io.Writer) (string, error) {
	fd := int(terminal.Fd())
	before, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return firstLine(terminal)
	}
	silent := *before
	silent.Lflag &^= unix.ECHO
	if err := unix.IoctlSetTermios(fd, unix.TCSETSF, &silent); err != nil {
		return "", errors.New("the terminal would show the token; use --token-file")
	}
	defer func() {
		_ = unix.IoctlSetTermios(fd, unix.TCSETSF, before)
		_, _ = fmt.Fprintln(out)
	}()
	if _, err := fmt.Fprint(out, "Token (it is not shown): "); err != nil {
		return "", err
	}
	type answer struct {
		line string
		err  error
	}
	typed := make(chan answer, 1)
	go func() {
		line, err := firstLine(terminal)
		typed <- answer{line, err}
	}()
	select {
	case got := <-typed:
		return got.line, got.err
	case <-ctx.Done():
		return "", errors.New("canceled")
	}
}
