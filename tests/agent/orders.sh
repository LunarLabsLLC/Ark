untaken="unconfirmed, open, no outcome"
carried_out="confirmed, ended, done"
progress_of() {
  jq -r --argjson number "$1" '[.data[] | select(.number == $number)
    | [if .confirmed_at then "confirmed" else "unconfirmed" end, if .ended_at then "ended" else "open" end, .outcome // "no outcome"] | join(", ")] | join("; ")'
}
