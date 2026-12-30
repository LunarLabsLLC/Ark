package bucket

import (
	"slices"

	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3"
)

var Kinds = []string{"minio", "versitygw", "ceph"}

var withoutLock = map[string][]string{
	"minio":     {s3.NoObjectLock, s3.NoBucketLock},
	"versitygw": {s3.NoObjectLock, s3.NoBucketLock},
	"ceph":      {s3.NoLockFound, s3.NoBucketLock},
}

func LockOf(provider string, answer s3.Answer) string {
	if answer.Lock == "" && slices.Contains(withoutLock[KindOf(provider)], answer.Code) {
		return s3.Unlocked
	}
	return answer.Lock
}
