package engine

import (
	"context"
	"encoding/json"
)

func create(ctx context.Context, r Repository) Result {
	run := func(password string, command ...string) ([]byte, Code) {
		as := r
		as.Password = password
		exit, out, code := execute(ctx, as, common(command...))
		if code == Complete {
			code = exitCode(Create, exit)
		}
		return out, code
	}
	out, code := run(r.Password, "init", "--repository-version", "2")
	if code != Complete {
		return Result{Code: code}
	}
	made := Result{Code: Complete, Repository: initialized(out)}
	if _, code = run(r.Password, "key", "add", "--new-password-file", "/proc/self/fd/5"); code != Complete {
		return Result{Code: code}
	}
	if out, code = run(r.Password, "key", "list", "--no-lock"); code != Complete {
		return Result{Code: code}
	}
	daily, recovery := opened(out)
	if out, code = run(r.Recovery, "key", "list", "--no-lock"); code != Complete {
		return Result{Code: code}
	}
	made.Recovery, made.Daily = opened(out)
	if made.Daily != daily || made.Recovery != recovery || !made.Valid(Create) {
		return Result{Code: BadOutput}
	}
	return made
}

func initialized(output []byte) string {
	var answer struct {
		Type string `json:"message_type"`
		ID   string
	}
	if json.Unmarshal(output, &answer) != nil || answer.Type != "initialized" {
		return ""
	}
	return answer.ID
}

func opened(output []byte) (with, other string) {
	var files []struct {
		Current bool
		ID      string
	}
	switch {
	case json.Unmarshal(output, &files) != nil || len(files) != 2 || files[0].Current == files[1].Current:
		return "", ""
	case files[0].Current:
		return files[0].ID, files[1].ID
	}
	return files[1].ID, files[0].ID
}
