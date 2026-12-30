package bucket

import (
	"strings"
	"testing"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3"
)

func TestAddress(t *testing.T) {
	for typed, want := range map[string]string{
		"https://s3.example.com": "https://s3.example.com", " HTTPS://S3.Example.com:443/ ": "https://s3.example.com", "https://s3.example.com:09000": "https://s3.example.com:9000",
		"https://192.0.2.1": "https://192.0.2.1", "http://s3.example.com": "", "s3.example.com": "", "https://": "", "https://s3.example.com/bucket": "",
		"https://s3.example.com?": "", "https://s3.example.com?a=b": "", "https://s3.example.com#a": "", "https://key:secret@s3.example.com": "", "https://s3.example.com:": "",
		"https://s3.example.com:0": "", "https://s3.example.com:65536": "", "https://s3.example.com.": "", "https://ſ3.example.com": "", "https://s3_example.com": "",
		"https://s3%2eexample.com": "", "https://[::1]": "", "https://" + strings.Repeat("a", 254): "",
	} {
		if got, usable := Address(typed); got != want || usable != (want != "") {
			t.Errorf("Address(%q) = %q, %v, want %q", typed, got, usable, want)
		}
	}
}

func TestCheck(t *testing.T) {
	for field, places := range map[string][]Place{
		"":         {{}, {Provider: "minio-home"}, {Provider: "versitygw"}, {Prefix: "a/b.c/d_e-f/"}, {Bucket: "a.b-1"}},
		"provider": {{Provider: "aws"}, {Provider: "Minio"}, {Provider: "minio-"}, {Provider: "minio home"}, {Provider: "minio-" + strings.Repeat("a", 58)}},
		"address":  {{Address: "http://s3.example.com"}},
		"bucket":   {{Bucket: "ab"}, {Bucket: "Upper"}, {Bucket: "a/b"}, {Bucket: "-ab"}, {Bucket: strings.Repeat("a", 64)}},
		"prefix":   {{Prefix: "a"}, {Prefix: "/"}, {Prefix: "/a/"}, {Prefix: "a//"}, {Prefix: "../"}, {Prefix: "a/./"}, {Prefix: "a b/"}, {Prefix: "*/"}, {Prefix: strings.Repeat("a", 512) + "/"}},
	} {
		for _, place := range places {
			for into, usual := range map[*string]string{&place.Provider: "minio", &place.Address: "https://s3.example.com", &place.Bucket: "backups"} {
				if *into == "" {
					*into = usual
				}
			}
			var fields validate.Fields
			place.Check(&fields)
			if err := fields.Err(); (err == nil) != (field == "") {
				t.Errorf("%+v with a wrong %q: %v", place, field, err)
			}
		}
	}
}

func TestOnlyAKnownAnswerMeansNoLock(t *testing.T) {
	for _, kind := range Kinds {
		known, foreign := s3.NoObjectLock, s3.NoLockFound
		if kind == "ceph" {
			known, foreign = foreign, known
		}
		for code, want := range map[string]string{
			known: s3.Unlocked, s3.NoBucketLock: s3.Unlocked, foreign: "", "": "", s3.AccessDenied: "", "NoSuchKey": "", "InvalidRequest": "",
		} {
			if got := LockOf(kind+"-home", s3.Answer{Code: code}); got != want {
				t.Errorf("%s with %q = %q, want %q", kind, code, got, want)
			}
		}
		for _, lock := range []string{s3.Unlocked, s3.Locked} {
			if got := LockOf(kind, s3.Answer{Lock: lock}); got != lock {
				t.Errorf("%s with the lock %q = %q", kind, lock, got)
			}
		}
	}
	if got := LockOf("aws", s3.Answer{Code: s3.NoObjectLock}); got != "" {
		t.Errorf("a provider that was not tried = %q", got)
	}
}
