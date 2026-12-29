#!/usr/bin/env bash
set -uo pipefail
cd "$(dirname "$0")"
out="${ARK_REPLAY_OUT:-/tmp/ark-schema}"
pages=(../data-model.md ../data-model-later.md)
fixtures=(stubs.sql seed.sql cases.sql sessions.sql)
declare -A images=(
  [16]=postgres@sha256:8c56a5f8982cf54400049fdfa1887ac6c3894f9a3c2e1c96646a69a7b9751084
  [18]=postgres@sha256:6ffe8a1f493d046f17c6ba72238347d9b9c63bf90d1dd385ecee394942eaf8bc
)
mkdir -p "$out"
statements() { awk '/^```sql$/ { on = 1; next } /^```$/ { on = 0 } on' "$1"; }
digest() { sha256sum | cut -d' ' -f1; }
one() {
  local image="${images[$1]}" result="$out/postgres-$1.md" id tries=0 total failed problems
  id=$(docker run --rm -d --network none -e POSTGRES_HOST_AUTH_METHOD=trust --tmpfs /var/lib/postgresql "$image") || return 1
  until docker exec "$id" pg_isready -q -h 127.0.0.1 -U postgres; do
    tries=$((tries + 1))
    [ "$tries" -lt 200 ] || { docker stop "$id" >/dev/null; return 1; }
    sleep 0.3
  done
  sql() { docker exec -i "$id" psql -X -q -h 127.0.0.1 -U postgres -v ON_ERROR_STOP=1 "$@"; }
  problems=$({ cat stubs.sql; for page in "${pages[@]}"; do statements "$page"; done; cat seed.sql cases.sql sessions.sql; } |
    sql -o /dev/null 2>&1 | grep -v NOTICE | head -20)
  {
    echo "Image: $image"
    sql -Atc 'SELECT version()'
    for page in "${pages[@]}"; do echo "Statements of $(basename "$page"): SHA-256 $(statements "$page" | digest)"; done
    for file in "${fixtures[@]}"; do echo "$file: SHA-256 $(digest < "$file")"; done
    [ -z "$problems" ] || printf '\n%s\n' "$problems"
    echo
    echo '| Part | Case | Expected | Got | |'
    echo '| --- | --- | --- | --- | --- |'
    sql -At -c "SELECT format('| %s | %s | %s | %s | %s |', part, name, expected, got, CASE WHEN expected = got THEN 'same' ELSE 'DIFFERENT' END) FROM results ORDER BY number"
    echo
    sql -At -c "SELECT format('Cases: %s, differences: %s', count(*), count(*) FILTER (WHERE expected <> got)) FROM results"
  } > "$result" 2>&1
  total=$(sql -Atc 'SELECT count(*) FROM results')
  failed=$(sql -Atc 'SELECT count(*) FROM results WHERE expected IS DISTINCT FROM got')
  docker stop "$id" >/dev/null
  [ -z "$problems" ] && [ "$failed" = 0 ] && [ "$total" = "$(cat cases.sql sessions.sql | grep -cE '^SELECT (replay|second_session)\(')" ]
}
one 16 & first=$!
one 18 & second=$!
wait "$first"; a=$?
wait "$second"; b=$?
grep -hE '^PostgreSQL|^psql|ERROR|DIFFERENT|^Cases' "$out"/postgres-*.md
[ "$a" = 0 ] && [ "$b" = 0 ]
