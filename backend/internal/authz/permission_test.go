package authz

import (
	"slices"
	"testing"
)

func TestBuiltInRolesNest(t *testing.T) {
	t.Parallel()
	for i := 1; i < len(BuiltInRoles); i++ {
		higher, lower := BuiltInRoles[i-1], BuiltInRoles[i]
		if !higher.Permissions.Covers(lower.Permissions) || lower.Permissions.Covers(higher.Permissions) {
			t.Errorf("%s does not have everything of %s and more", higher.Key, lower.Key)
		}
	}
}

func TestDangerousRightsAreSeparate(t *testing.T) {
	t.Parallel()
	ofSection19 := Set{
		BackupRead, BackupCreate, ContentsRelease, RestoreNew, RestoreOverwrite, RepositoryManage, BackupDelete, RetentionChange, EncryptionManage, AgentManage,
		HookManage, ApprovalDecide, ApproverManage,
	}
	if !All.Covers(ofSection19) || len(All) != len(slices.Compact(slices.Sorted(slices.Values(All)))) {
		t.Error("a right is missing or has two names")
	}
	for _, role := range BuiltInRoles {
		if role.Permissions.Has(ApprovalDecide) {
			t.Errorf("%s decides about approvals without being named an approver", role.Key)
		}
		if role.Key == RoleOwner {
			continue
		}
		if held := role.Permissions.Intersect(Set{ContentsRelease, RestoreNew, RestoreOverwrite, BackupDelete, RetentionChange, EncryptionManage, ApproverManage}); len(held) > 0 {
			t.Errorf("%s has %v", role.Key, held)
		}
	}
	if !All.Covers(InProject) || InProject.Has(EncryptionManage) || len(InProject.Intersect(Administrator)) > 0 {
		t.Error("a role for one project gives rights over the organization")
	}
}

func TestKeysOnlyReadAndCreateBackups(t *testing.T) {
	t.Parallel()
	if want := (Set{OrgRead, MemberRead, APIKeyRead, AuditRead, ProjectRead, BackupRead, BackupCreate}); !slices.Equal(Scopes, want) {
		t.Errorf("a key can have %v, want %v", Scopes, want)
	}
}

func TestSetOperations(t *testing.T) {
	t.Parallel()
	a, b := Set{OrgRead, BackupRead}, Set{BackupRead, BackupCreate}
	if got := a.Intersect(b); !slices.Equal(got, Set{BackupRead}) {
		t.Errorf("intersect = %v", got)
	}
	if got := a.Union(b); !slices.Equal(got, Set{OrgRead, BackupRead, BackupCreate}) {
		t.Errorf("union = %v", got)
	}
	if got := a.Without(b); !slices.Equal(got, Set{OrgRead}) {
		t.Errorf("without = %v", got)
	}
	if a.Covers(b) || !a.Covers(Set{OrgRead}) || !a.Covers(nil) {
		t.Error("covers is wrong")
	}
}
