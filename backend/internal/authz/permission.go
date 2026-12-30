package authz

import (
	"slices"
	"strings"
)

type Permission string

const (
	OrgRead              Permission = "org:read"
	OrgUpdate            Permission = "org:update"
	MemberRead           Permission = "member:read"
	MemberManage         Permission = "member:manage"
	RoleManage           Permission = "role:manage"
	TeamManage           Permission = "team:manage"
	ServiceAccountManage Permission = "service_account:manage"
	APIKeyRead           Permission = "api_key:read"
	APIKeyCreate         Permission = "api_key:create"
	APIKeyRevoke         Permission = "api_key:revoke"
	AuditRead            Permission = "audit:read"
	ProjectCreate        Permission = "project:create"
	ProjectRead          Permission = "project:read"
	ProjectUpdate        Permission = "project:update"
	ProjectGrant         Permission = "project:grant"
	ProjectDelete        Permission = "project:delete"

	BackupRead       Permission = "backup:read"
	BackupCreate     Permission = "backup:create"
	ContentsRelease  Permission = "contents:release"
	RestoreNew       Permission = "restore:new"
	RestoreOverwrite Permission = "restore:overwrite"
	RepositoryManage Permission = "repository:manage"
	BackupDelete     Permission = "backup:delete"
	RetentionChange  Permission = "retention:change"
	EncryptionManage Permission = "encryption:manage"
	AgentManage      Permission = "agent:manage"
	HookManage       Permission = "hook:manage"
	ApprovalDecide   Permission = "approval:decide"
	ApproverManage   Permission = "approver:manage"
)

var All = Set{
	OrgRead, OrgUpdate, MemberRead, MemberManage, RoleManage, TeamManage, ServiceAccountManage,
	APIKeyRead, APIKeyCreate, APIKeyRevoke, AuditRead, ProjectCreate, ProjectRead, ProjectUpdate, ProjectGrant, ProjectDelete,
	BackupRead, BackupCreate, ContentsRelease, RestoreNew, RestoreOverwrite, RepositoryManage, BackupDelete, RetentionChange,
	EncryptionManage, AgentManage, HookManage, ApprovalDecide, ApproverManage,
}

var InProject = Set{
	ProjectRead, ProjectUpdate, ProjectGrant, ProjectDelete,
	BackupRead, BackupCreate, ContentsRelease, RestoreNew, RestoreOverwrite, RepositoryManage, BackupDelete, RetentionChange, AgentManage, HookManage,
}

var Scopes = Set{OrgRead, MemberRead, APIKeyRead, AuditRead, ProjectRead, BackupRead, BackupCreate}

var Administrator = Set{MemberManage, RoleManage}

var ownerOnly = Set{ContentsRelease, RestoreNew, RestoreOverwrite, BackupDelete, RetentionChange, EncryptionManage, ApproverManage}

type Set []Permission

func (s Set) Has(p Permission) bool {
	return slices.Contains(s, p)
}

func (s Set) Covers(other Set) bool {
	return len(other.Without(s)) == 0
}

func (s Set) Intersect(other Set) Set {
	return s.filter(other.Has)
}

func (s Set) Without(other Set) Set {
	return s.filter(func(p Permission) bool { return !other.Has(p) })
}

func (s Set) Union(other Set) Set {
	return append(slices.Clone(s), other.Without(s)...)
}

func (s Set) filter(keep func(Permission) bool) Set {
	out := Set{}
	for _, p := range s {
		if keep(p) {
			out = append(out, p)
		}
	}
	return out
}

func (s Set) names() []string {
	names := make([]string, len(s))
	for i, p := range s {
		names[i] = string(p)
	}
	return names
}

const RoleOwner = "owner"

type BuiltInRole struct {
	Key, Name   string
	Permissions Set
}

var BuiltInRoles = []BuiltInRole{
	{RoleOwner, "Owner", All.Without(Set{ApprovalDecide})},
	{"admin", "Admin", All.Without(ownerOnly).Without(Set{ApprovalDecide})},
	{"operator", "Operator", Set{OrgRead, MemberRead, ProjectRead, APIKeyRead, APIKeyCreate, BackupRead, BackupCreate, AgentManage}},
	{"viewer", "Viewer", Set{OrgRead, MemberRead, ProjectRead, BackupRead}},
	{"project-member", "Project Member", Set{OrgRead}},
}

func IsBuiltInRoleName(name string) bool {
	return slices.ContainsFunc(BuiltInRoles, func(r BuiltInRole) bool { return strings.EqualFold(r.Name, name) })
}
