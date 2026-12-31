core_dir="$(sudo mktemp -d /run/ark-core.XXXXXXXX)"
pattern="$(cat /proc/sys/kernel/core_pattern)"
restore() {
  printf '%s\n' "$pattern" | sudo tee /proc/sys/kernel/core_pattern >/dev/null
  sudo rm -f "$core_dir/forward" "$core_dir/called"
  sudo rmdir "$core_dir"
}
trap restore EXIT
for prefix in @ @@; do
  printf '%s%s/socket\n' "$prefix" "$core_dir" | sudo tee /proc/sys/kernel/core_pattern >/dev/null
  test "$(cat /proc/sys/kernel/core_pattern)" = "$prefix$core_dir/socket"
  override core_pattern
  echo "Arch backup, check and create refused the $prefix socket pattern"
done
init="$(docker inspect -f '{{.State.Pid}}' "$machine")"
sudo tee "$core_dir/forward" >/dev/null <<'FORWARD'
set -eu
init="$1"
host="$2"
shift 2
pid="$(awk '/^NSpid:/ {print $3}' "/proc/$host/status")"
test -n "$pid"
test "/proc/$host/ns/pid" -ef "/proc/$init/root/proc/$pid/ns/pid"
touch "${0%/*}/called"
exec /usr/bin/nsenter -t "$init" -m -p -- /usr/lib/systemd/systemd-coredump "$pid" "$@"
FORWARD
printf '|/bin/bash %s/forward %s %%P %%u %%g %%s %%t %%c %%h %%d\n' "$core_dir" "$init" | sudo tee /proc/sys/kernel/core_pattern >/dev/null
test "$(cat /proc/sys/kernel/core_pipe_limit)" -gt 0
docker exec "$machine" env -i ARK_CORE_CONTROL=active /usr/bin/bash -c 'ulimit -c unlimited && kill -ABRT $$' || test "$?" = 134
sudo test -e "$core_dir/called"
on 'for i in $(seq 50); do
  if journalctl -b -o export --no-pager -t systemd-coredump | grep -aF ARK_CORE_CONTROL=active >/dev/null; then exit 0; fi
  sleep 0.2
done; exit 1'
echo "Arch systemd-coredump recorded the control environment"
sudo rm "$core_dir/called"
override crash Environment=ARK_ENGINE_CRASH=1
sudo test ! -e "$core_dir/called"
echo "Arch collector not called by any job"
