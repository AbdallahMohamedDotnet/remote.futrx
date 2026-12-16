#!/bin/bash
# main.sh runs on the remote machine in the main connection. Argument: the
# command's ID. It waits for the payload the leash stores, then runs the
# command in a session of its own, with the connection's stdin, stdout, and
# stderr untouched, and exits with the command's status (128 plus the signal
# number when a signal ended it). The command's own process ID is also its
# group ID; it is written to <folder>/group for the leash to signal.
__remote_run_id=$1
__remote_run_dir=/tmp/remote-ssh-$1
if [ "${BASH_VERSINFO[0]}" -lt 4 ] || { [ "${BASH_VERSINFO[0]}" -eq 4 ] && [ "${BASH_VERSINFO[1]}" -lt 4 ]; }; then
  echo "remote-run: bash 4.4 or newer is needed on the remote machine" >&2
  exit 127
fi
for ((__remote_run_i = 0; __remote_run_i < 300; __remote_run_i++)); do
  [ -e "$__remote_run_dir/payload" ] && break
  sleep 0.1
done
if [ ! -f "$__remote_run_dir/payload" ] || [ -L "$__remote_run_dir" ] || [ ! -O "$__remote_run_dir" ]; then
  echo "remote-run: the command was not received" >&2
  exit 125
fi
__remote_run_child=$(
  cat <<'CHILD'
__remote_run_dir=$1
echo $$ >"$__remote_run_dir/group" || exit 97
mapfile -d '' -t __remote_run_items <"$__remote_run_dir/payload" || exit 96
rm -f -- "$__remote_run_dir/payload"
__remote_run_n=${__remote_run_items[0]}
case $__remote_run_n in
  '' | *[!0-9]*) exit 96 ;;
esac
[ "${#__remote_run_items[@]}" -ge $((__remote_run_n + 3)) ] || exit 96
__remote_run_cwd=${__remote_run_items[__remote_run_n + 1]}
__remote_run_bin=${__remote_run_items[__remote_run_n + 2]}
__remote_run_args=("${__remote_run_items[@]:__remote_run_n + 3}")
if [ -n "$__remote_run_cwd" ]; then
  cd -- "$__remote_run_cwd" || exit 99
fi
printf '\nremote-run-start %s\n' "$2"
for ((__remote_run_i = 1; __remote_run_i <= __remote_run_n; __remote_run_i++)); do
  export -- "${__remote_run_items[__remote_run_i]}" || exit 98
done
exec -- "$__remote_run_bin" "${__remote_run_args[@]}"
CHILD
)
# From here on this shell says nothing of its own: its stderr goes nowhere, so
# a report of the command's death can never be mixed into the command's own
# stderr, which the command receives on its own descriptor 2.
exec 7>&2 2>/dev/null
setsid -w bash -c "$__remote_run_child" remote-child "$__remote_run_dir" "$__remote_run_id" 2>&7 7>&-
__remote_run_status=$?
if read -r __remote_run_group 2>/dev/null <"$__remote_run_dir/group" && [[ $__remote_run_group =~ ^[0-9]+$ ]] && [ "$__remote_run_group" -gt 1 ]; then
  kill -KILL -- "-$__remote_run_group" 2>/dev/null
fi
rm -f -- "$__remote_run_dir/group"
exit "$__remote_run_status"
