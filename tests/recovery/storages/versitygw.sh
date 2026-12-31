server=http://ark:ark-at-test@127.0.0.1:17070
inside=http://versitygw:7070 ending=deleted
storage_version() { docker compose -f "$compose" exec -T versitygw versitygw --version | sed -n 's/^Version *: /VersityGW /p'; }
create_credential() {
  s3 PATCH "$server/create-user" "<Account><Access>$1</Access><Secret>$3</Secret><Role>user</Role></Account>"
  s3 PUT "$server/$bucket?policy=" "$(policy "$2" | jq -c --arg user "$1" '.Statement[].Principal = {AWS: $user}')"
}
disable_credential() { s3 PATCH "$server/delete-user?access=$1"; }
sealed_repository() { :; }
without_provider_key() {
  s3 GET "$server/$bucket?encryption=" > "$work/out"
  row "the provider's own encryption key: does not apply, VersityGW has none and answers" NotImplemented "$(grep -o '<Code>[^<]*' "$work/out" | cut -d'>' -f2)" >> "$work/missing"
}
