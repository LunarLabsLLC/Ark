server=http://ark:ark-at-test@127.0.0.1:18000
inside=http://ceph:7480 ending=deleted
storage_version() { docker compose -f "$compose" exec -T ceph ceph --version; }
create_credential() {
  s3 PUT "$server/admin/user?access-key=$1&display-name=$1&secret-key=$3&uid=$1" "" -o /dev/null
  allow "arn:aws:iam:::user/$1" "$2"
}
disable_credential() { s3 DELETE "$server/admin/user?uid=$1"; statements='[]'; }
