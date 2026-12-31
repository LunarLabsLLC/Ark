package engine

import (
	"bytes"
	"encoding/json"
	"io"
	"regexp"
)

type Code string

const (
	Complete      Code = "complete"
	Partial       Code = "partial backup"
	Failed        Code = "restic failed"
	RuntimeError  Code = "restic runtime error"
	MissingRepo   Code = "repository missing"
	Locked        Code = "repository locked"
	WrongPassword Code = "wrong repository password"
	MissingKey    Code = "local password file missing or unreadable"
	Canceled      Code = "job canceled"
	TimedOut      Code = "job timed out"
	BadOutput     Code = "invalid or excessive restic output"
	BadChecksum   Code = "restic checksum mismatch"
	Closed        Code = "restic gate G4 closed"
	Invalid       Code = "invalid engine request"
	NoPID         Code = "private PID namespace required"
	NoNetwork     Code = "private network namespace required"
	NoMount       Code = "private mount namespace with bounded staging required"
	NoIPC         Code = "private IPC namespace required"
	NoDevices     Code = "private devices required"
	NoFilter      Code = "job syscall filter required"
	NoCore        Code = "locked one-byte core limit required"
	NoFamilies    Code = "IPv4-only socket filter required"
	NoNamespaces  Code = "namespace restrictions required"
	NoProfile     Code = "isolated user and capability profile required"
	NoUnit        Code = "systemd job unavailable, requires private PID, network and mount namespaces"
	NoProxy       Code = "job proxy unavailable"
	NotConnected  Code = "systemd socket unavailable, no job started"
)

type Result struct {
	Code       Code
	Snapshot   string
	Files      uint64
	Bytes      uint64
	Repository string
	Daily      string
	Recovery   string
}

func (r Result) Valid(profile Profile) bool {
	codeOnly := r == (Result{Code: r.Code})
	switch r.Code {
	case Complete:
		switch profile {
		case Backup:
			return fullID.MatchString(r.Snapshot)
		case Create:
			return r == (Result{Code: Complete, Repository: r.Repository, Daily: r.Daily, Recovery: r.Recovery}) &&
				fullID.MatchString(r.Repository) && fullID.MatchString(r.Daily) && fullID.MatchString(r.Recovery) && r.Daily != r.Recovery
		}
		return profile == Check && codeOnly
	case Partial:
		return profile == Backup && (codeOnly || fullID.MatchString(r.Snapshot))
	case Failed, RuntimeError, MissingRepo, Locked, WrongPassword, MissingKey, Canceled, TimedOut,
		BadOutput, BadChecksum, Closed, Invalid, NoPID, NoNetwork, NoMount, NoIPC, NoDevices, NoFilter,
		NoCore, NoFamilies, NoNamespaces, NoProfile, NoUnit, NoProxy:
		return codeOnly
	}
	return false
}

func exitCode(profile Profile, exit int) Code {
	switch exit {
	case 0:
		return Complete
	case 2:
		return RuntimeError
	case 3:
		if profile == Backup {
			return Partial
		}
	case 10:
		return MissingRepo
	case 11:
		return Locked
	case 12:
		return WrongPassword
	case 130:
		return Canceled
	}
	return Failed
}

var fullID = regexp.MustCompile("^[0-9a-f]{64}$")

func result(profile Profile, exit int, output []byte) Result {
	code := exitCode(profile, exit)
	if code != Complete && code != Partial {
		return Result{Code: code}
	}
	decoder := json.NewDecoder(bytes.NewReader(output))
	type message struct {
		Type     string  `json:"message_type"`
		Snapshot string  `json:"snapshot_id"`
		Files    *uint64 `json:"total_files_processed"`
		Bytes    *uint64 `json:"total_bytes_processed"`
		Errors   *uint64 `json:"num_errors"`
	}
	var summary message
	for {
		var record message
		if err := decoder.Decode(&record); err == io.EOF {
			break
		} else if err != nil || summary.Type != "" {
			return Result{Code: BadOutput}
		}
		switch record.Type {
		case "status":
			continue
		case "summary":
			summary = record
		default:
			return Result{Code: BadOutput}
		}
	}
	if summary.Type == "summary" {
		if profile == Check && summary.Errors != nil && *summary.Errors == 0 {
			return Result{Code: Complete}
		}
		if profile == Backup && fullID.MatchString(summary.Snapshot) && summary.Files != nil && summary.Bytes != nil {
			return Result{Code: code, Snapshot: summary.Snapshot, Files: *summary.Files, Bytes: *summary.Bytes}
		}
	}
	if code == Partial {
		return Result{Code: Partial}
	}
	return Result{Code: BadOutput}
}

func found(output []byte, id string) bool {
	var snapshots []struct{ ID string }
	return fullID.MatchString(id) && json.Unmarshal(output, &snapshots) == nil && len(snapshots) == 1 && snapshots[0].ID == id
}
