package bucket

import "encoding/json"

const program = "ark-server "

const (
	RecordAddress      = "record-address"
	RecordBucket       = "record-bucket"
	RecordPBSBucket    = "record-pbs-bucket"
	RecordNoPBSBuckets = "record-no-pbs-buckets"
)

func Commands(p Place, organization string) []string {
	return []string{
		program + RecordAddress + " " + p.Address + " " + p.Provider,
		program + RecordBucket + " " + p.Provider + " " + p.Bucket + " " + organization,
		program + RecordNoPBSBuckets,
	}
}

type Policies struct {
	Reader      string `json:"reader"`
	Maintenance string `json:"maintenance"`
}

type policy struct {
	Version   string      `json:"Version"`
	Statement []statement `json:"Statement"`
}

type statement struct {
	Effect   string   `json:"Effect"`
	Action   []string `json:"Action"`
	Resource []string `json:"Resource"`
}

func PoliciesFor(p Place) Policies {
	return Policies{
		Reader: p.policy("s3:GetObject", "s3:GetObjectVersion"),
		Maintenance: p.policy("s3:GetObject", "s3:GetObjectVersion", "s3:PutObject", "s3:DeleteObject", "s3:AbortMultipartUpload",
			"s3:GetObjectRetention", "s3:GetObjectLegalHold"),
	}
}

func (p Place) policy(allowed ...string) string {
	objects := []string{"arn:aws:s3:::" + p.Bucket + "/" + p.Prefix + "*"}
	text, err := json.MarshalIndent(policy{Version: "2012-10-17", Statement: []statement{
		{Effect: "Allow", Action: []string{"s3:ListBucket"}, Resource: []string{"arn:aws:s3:::" + p.Bucket}},
		{Effect: "Allow", Action: allowed, Resource: objects},
		{Effect: "Deny", Action: []string{"s3:DeleteObjectVersion", "s3:BypassGovernanceRetention"}, Resource: objects},
	}}, "", "  ")
	if err != nil {
		panic(err)
	}
	return string(text)
}
