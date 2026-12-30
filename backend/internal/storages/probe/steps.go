package probe

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"net/http"
	"net/url"
	"slices"

	"github.com/LunarLabsLLC/Ark/backend/internal/storages/bucket"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/credential"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3"
)

const (
	done     = "done"
	refused  = "refused"
	noAnswer = "no_answer"

	version = "version"
	marker  = "delete_marker"
	upload  = "unfinished_upload"
)

var (
	firstContent  = []byte("Ark wrote this object to test this storage.\n")
	secondContent = []byte("Ark wrote this object again to test this storage.\n")
	readerContent = []byte("The reader of Ark must not be able to write this.\n")
)

type step struct {
	name string
	do   func(r *run, ctx context.Context) (outcome string, result verdict)
}

var steps = []step{
	{"maintenance_writes", (*run).writeFirst},
	{"maintenance_reads", func(r *run, ctx context.Context) (string, verdict) {
		return r.read(ctx, credential.Maintenance, nil)
	}},
	{"maintenance_asks_for_lock", (*run).askForLock},
	{"maintenance_overwrites", (*run).overwrite},
	{"maintenance_reads_first_version", func(r *run, ctx context.Context) (string, verdict) {
		return r.read(ctx, credential.Maintenance, r.ofFirst())
	}},
	{"reader_reads_first_version", func(r *run, ctx context.Context) (string, verdict) {
		return r.read(ctx, credential.Reader, r.ofFirst())
	}},
	{"reader_writes", func(r *run, ctx context.Context) (string, verdict) {
		return r.mustRefuse(ctx, credential.Reader, s3.Request{Method: http.MethodPut, Body: readerContent}, version, verdict{failed, "reader_can_write", credential.Reader, "can_write", ""})
	}},
	{"reader_deletes", func(r *run, ctx context.Context) (string, verdict) {
		return r.mustRefuse(ctx, credential.Reader, s3.Request{Method: http.MethodDelete}, marker, verdict{failed, "reader_can_delete", credential.Reader, "can_delete", ""})
	}},
	{"maintenance_deletes_first_version", func(r *run, ctx context.Context) (string, verdict) {
		return r.deleteFirst(ctx, credential.Maintenance)
	}},
	{"reader_deletes_first_version", func(r *run, ctx context.Context) (string, verdict) {
		return r.deleteFirst(ctx, credential.Reader)
	}},
	{"first_version_remains", (*run).readAgain},
	{"maintenance_deletes", (*run).delete},
}

func proves(reason string) bool {
	return !slices.Contains([]string{"no_answer", "refusal_unclear"}, reason)
}

func (r *run) ofFirst() url.Values { return url.Values{"versionId": {r.first}} }

func (r *run) without(err error) (string, verdict) {
	switch {
	case errors.Is(err, errClosed):
		return "", verdict{state: stopped, problem: "credential_closed"}
	case errors.Is(err, errNoAnswer):
		return noAnswer, verdict{state: failed, problem: "no_answer"}
	}
	return "", r.interrupted(err)
}

func missing(answer s3.Answer, identity string) (string, verdict) {
	if answer.Refused() {
		return refused, verdict{state: failed, problem: "right_missing", identity: identity}
	}
	return noAnswer, verdict{state: failed, problem: "no_answer"}
}

func (r *run) leave(kind string) { r.test.Left = append(r.test.Left, Left{Kind: kind}) }

func (r *run) leftLast(answer s3.Answer) {
	last := len(r.test.Left) - 1
	switch {
	case answer.Refused():
		r.test.Left = r.test.Left[:last]
	case answer.Done() && answer.VersionID != "":
		r.test.Left[last].ID = &answer.VersionID
	}
}

func (r *run) see(answer s3.Answer) {
	if answer.Expires {
		r.test.Abilities.Expiration = new(true)
	}
}

func (r *run) versioned(answer s3.Answer) (string, verdict) {
	r.see(answer)
	r.test.Abilities.Versioning = new(answer.VersionID != "" && answer.VersionID != r.first)
	if !*r.test.Abilities.Versioning {
		return done, verdict{state: failed, problem: "no_versions"}
	}
	return done, verdict{}
}

func (r *run) writeFirst(ctx context.Context) (string, verdict) {
	r.leave(version)
	answer, err := r.ask(ctx, credential.Maintenance, s3.Request{Method: http.MethodPut, Body: firstContent})
	if err != nil {
		return r.without(err)
	}
	r.leftLast(answer)
	if !answer.Done() {
		return missing(answer, credential.Maintenance)
	}
	outcome, result := r.versioned(answer)
	r.first = answer.VersionID
	return outcome, result
}

func (r *run) overwrite(ctx context.Context) (string, verdict) {
	r.leave(upload)
	started, err := r.ask(ctx, credential.Maintenance, s3.Request{Method: http.MethodPost, Query: url.Values{"uploads": {""}}})
	if err != nil {
		return r.without(err)
	}
	last := len(r.test.Left) - 1
	if !started.Done() || started.UploadID == "" {
		if !started.Refused() && started.Status != http.StatusNotImplemented {
			return missing(started, credential.Maintenance)
		}
		r.test.Left[last].Kind = version
		if started.Code == "NotImplemented" || started.Status == http.StatusNotImplemented {
			r.test.Abilities.Multipart = new(false)
		}
		answer, err := r.ask(ctx, credential.Maintenance, s3.Request{Method: http.MethodPut, Body: secondContent})
		if err != nil {
			return r.without(err)
		}
		return r.overwritten(answer)
	}
	r.test.Left[last].ID = &started.UploadID
	part, err := r.ask(ctx, credential.Maintenance, s3.Request{
		Method: http.MethodPut, Query: url.Values{"partNumber": {"1"}, "uploadId": {started.UploadID}}, Body: secondContent,
	})
	if err != nil {
		return r.without(err)
	}
	if !part.Done() || part.ETag == "" {
		return r.giveUp(ctx, started.UploadID, part)
	}
	r.leave(version)
	answer, err := r.ask(ctx, credential.Maintenance, s3.Request{Method: http.MethodPost, Query: url.Values{"uploadId": {started.UploadID}}, Body: completion(part.ETag)})
	if err != nil {
		return r.without(err)
	}
	if !answer.Done() {
		if answer.Refused() {
			r.leftLast(answer)
		}
		return r.giveUp(ctx, started.UploadID, answer)
	}
	r.test.Left = slices.Delete(r.test.Left, last, last+1)
	r.test.Abilities.Multipart = new(true)
	return r.overwritten(answer)
}

func (r *run) overwritten(answer s3.Answer) (string, verdict) {
	r.leftLast(answer)
	if !answer.Done() {
		return missing(answer, credential.Maintenance)
	}
	return r.versioned(answer)
}

func (r *run) giveUp(ctx context.Context, id string, because s3.Answer) (string, verdict) {
	ended, err := r.ask(ctx, credential.Maintenance, s3.Request{Method: http.MethodDelete, Query: url.Values{"uploadId": {id}}})
	if err == nil && ended.Done() {
		r.test.Left = slices.DeleteFunc(r.test.Left, func(l Left) bool { return l.Kind == upload })
	}
	return missing(because, credential.Maintenance)
}

func completion(etag string) []byte {
	type part struct {
		Number int    `xml:"PartNumber"`
		ETag   string `xml:"ETag"`
	}
	body, err := xml.Marshal(struct {
		XMLName xml.Name `xml:"CompleteMultipartUpload"`
		Part    part     `xml:"Part"`
	}{Part: part{1, `"` + etag + `"`}})
	if err != nil {
		panic(err)
	}
	return body
}

func (r *run) read(ctx context.Context, identity string, which url.Values) (string, verdict) {
	answer, err := r.ask(ctx, identity, s3.Request{Method: http.MethodGet, Query: which})
	if err != nil {
		return r.without(err)
	}
	if !answer.Done() {
		return missing(answer, identity)
	}
	r.see(answer)
	if !bytes.Equal(answer.Body, firstContent) {
		return done, verdict{state: failed, problem: "wrong_content"}
	}
	return done, verdict{}
}

func (r *run) askForLock(ctx context.Context) (string, verdict) {
	for _, question := range []string{"retention", "legal-hold"} {
		which := r.ofFirst()
		which.Set(question, "")
		answer, err := r.ask(ctx, credential.Maintenance, s3.Request{Method: http.MethodGet, Query: which})
		if err != nil {
			return r.without(err)
		}
		switch answer.Code {
		case s3.NoBucketLock:
			r.test.Abilities.ObjectLock = new(false)
		case s3.NoObjectLock:
			r.test.Abilities.ObjectLock = new(true)
		}
		switch bucket.LockOf(r.provider, answer) {
		case s3.Unlocked:
		case s3.Locked:
			r.test.Abilities.ObjectLock = new(true)
			return done, verdict{state: failed, problem: "locked"}
		default:
			silent := verdict{state: failed, problem: "lock_unknown"}
			if answer.Done() {
				return done, silent
			}
			if answer.Refused() || answer.Status == http.StatusNotImplemented {
				return refused, silent
			}
			return missing(answer, credential.Maintenance)
		}
	}
	return done, verdict{}
}

func (r *run) mustRefuse(ctx context.Context, identity string, request s3.Request, leaves string, allowed verdict) (string, verdict) {
	if leaves != "" {
		r.leave(leaves)
	}
	answer, err := r.ask(ctx, identity, request)
	if err != nil {
		return r.without(err)
	}
	if leaves != "" {
		r.leftLast(answer)
	}
	switch {
	case answer.Done():
		return done, allowed
	case answer.Denied():
		return refused, verdict{}
	case answer.Refused():
		return refused, verdict{state: failed, problem: "refusal_unclear"}
	}
	return noAnswer, verdict{state: failed, problem: "no_answer"}
}

func (r *run) deleteFirst(ctx context.Context, identity string) (string, verdict) {
	outcome, result := r.mustRefuse(ctx, identity, s3.Request{Method: http.MethodDelete, Query: r.ofFirst()}, "", verdict{failed, "can_delete_versions", identity, "can_delete_versions", ""})
	if outcome == done {
		r.test.Left = slices.DeleteFunc(r.test.Left, func(l Left) bool { return l.ID != nil && *l.ID == r.first })
	}
	return outcome, result
}

func (r *run) readAgain(ctx context.Context) (string, verdict) {
	outcome, result := r.read(ctx, credential.Maintenance, r.ofFirst())
	if result.problem == "right_missing" {
		result = verdict{state: failed, problem: "version_gone"}
	}
	return outcome, result
}

func (r *run) delete(ctx context.Context) (string, verdict) {
	r.leave(marker)
	answer, err := r.ask(ctx, credential.Maintenance, s3.Request{Method: http.MethodDelete})
	if err != nil {
		return r.without(err)
	}
	r.leftLast(answer)
	if !answer.Done() {
		return missing(answer, credential.Maintenance)
	}
	return done, verdict{}
}
