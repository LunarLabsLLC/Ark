server=http://ark:ark-at-test@127.0.0.1:19000
inside=http://minio:9000 ending=disabled
mc() { docker run --rm --network "$network" -e MC_HOST_root="http://ark:ark-at-test@minio:9000" -v "$work/policy.json:/policy.json:ro" cgr.dev/chainguard/minio-client@sha256:58b0008d2ad5b459cd384453030c8348b4002f592c3f85bb32e71f5e20b6538d admin "$@" >&2; }
storage_version() { docker compose -f "$compose" exec -T minio minio --version | head -1; }
create_credential() {
  policy "$2" > "$work/policy.json"
  mc user add root "$1" "$3" && mc policy create root "$1" /policy.json && mc policy attach root "$1" --user "$1"
}
disable_credential() { mc user disable root "$1"; }
provider() {
  docker rm -f "provider-$id" >/dev/null 2>&1
  docker run -d --name "provider-$id" --network "$network" -v "provider-$id:/data" -e MINIO_ROOT_USER=ark -e MINIO_ROOT_PASSWORD=ark-at-test "$@" "$minio" server /data >/dev/null
  local address; address="$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "provider-$id"):9000"
  curl -fs -o /dev/null --retry 60 --retry-delay 1 --retry-all-errors "http://$address/minio/health/ready" || exit 1
  sealed="http://ark:ark-at-test@$address"
}
sealed_repository() {
  provider_secret="provider:$(head -c 32 /dev/urandom | base64)"
  provider -e "MINIO_KMS_SECRET_KEY=$provider_secret"
  s3 PUT "$sealed/sealed"
  s3 PUT "$sealed/sealed?encryption=" '<ServerSideEncryptionConfiguration><Rule><ApplyServerSideEncryptionByDefault><SSEAlgorithm>aws:kms</SSEAlgorithm><KMSMasterKeyID>provider</KMSMasterKeyID></ApplyServerSideEncryptionByDefault></Rule></ServerSideEncryptionConfiguration>'
  environment=(-e AWS_ACCESS_KEY_ID=ark -e AWS_SECRET_ACCESS_KEY=ark-at-test)
  must source "restic -r s3:http://provider-$id:9000/sealed/web --password-file /root/daily-web init -q && restic -r s3:http://provider-$id:9000/sealed/web --password-file /root/daily-web key add -q --new-password-file /dev/stdin" < "$work/kit/recovery-password"
}
without_provider_key() {
  environment=(-e AWS_ACCESS_KEY_ID=ark -e AWS_SECRET_ACCESS_KEY=ark-at-test)
  local open="timeout 10 restic -r s3:http://provider-$id:9000/sealed/web --no-lock --password-file /root/kit/recovery-password snapshots"
  provider
  missing "the provider's own encryption key" 124 "KMS is not configured" "$open" "restic repeats the answer of the storage until \`timeout\` ends it. The cause is in the repeated lines, the last one names something else"
  provider -e "MINIO_KMS_SECRET_KEY=$provider_secret"
  back "the provider's own encryption key" "$open"
}
