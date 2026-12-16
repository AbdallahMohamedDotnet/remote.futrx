#!/bin/bash
# launch.sh runs on this server, one process tree per remote command.
# Arguments: the run folder and the command's ID. Nothing else reaches it: the
# command, its directory, and its environment are in <run>/<id>/payload.
#
# It starts two ssh connections. The leash carries the payload first, then a
# heartbeat every 5 seconds and the signals this script receives; its input
# stays open for the command's life, and the remote side stops the command
# when it ends or goes silent. The main connection carries the command's own
# stdin and stdout unframed, and its stderr is the command's stderr.
#
# File descriptors: 3 is the leash's input, 4 the main connection's output
# before the command starts, 5 the caller's stdin until it is handed over, 6
# the heartbeat's input (only this script holds its write end, so the
# heartbeat knows at once when this script is gone, even as a zombie), and 7
# the caller's stderr. Bash's own messages, such as job notices that quote
# this script, go to /dev/null: only say and the command's stderr reach the
# caller. Every child closes the descriptors it does not need.
LC_ALL=C
run=$1
id=$2
dir=$run/$id
alias=remote-sandbox
marker="remote-run-start $id"
start_limit=60

exec 7>&2 2>/dev/null

say() { printf 'remote-run: %s\n' "$1" >&7; }

# pause waits for the given number of seconds without starting a process.
pause() { read -r -t "$1" junk <>"$dir/idle"; }

# classify says, in fixed words, why a command could not start. It reads the
# ssh logs, which can hold the user name, only to match them, and never
# prints them.
classify() {
  local f
  for f in "$dir/main.log" "$dir/leash.log"; do
    if [ -s "$f" ] && grep -qiE 'host key verification failed|host key is known|host identification|host key for' "$f"; then
      say 'host key refused'; return
    fi
  done
  for f in "$dir/main.log" "$dir/leash.log"; do
    if [ -s "$f" ] && grep -qiE 'permission denied|authentication fail' "$f"; then
      say 'login refused'; return
    fi
  done
  say 'cannot connect'
}

# quote prints its argument as one word that a POSIX shell reads literally.
quote() {
  local s=${1//\'/\'\\\'\'}
  printf "'%s'" "$s"
}

# forward sends a signal word to the remote side over the leash.
forward() { printf '%s\n' "$1" >&3; }

# on_signal passes INT and TERM on. Before the command has started there is
# nothing to signal yet, so the word is kept and sent once it has.
on_signal() {
  pending=$1
  [ -n "$leash_open" ] && forward "$1"
}

# arm_killer ends the main connection five seconds from now. It is used
# once the leash has ended, because the remote side is then stopping the
# command, or has refused us.
arm_killer() {
  [ -n "$killer_pid" ] && return
  (
    exec >/dev/null 2>&1 </dev/null 3>&- 4>&- 5>&- 6>&- 7>&-
    trap '' INT TERM HUP
    pause 5
    kill -KILL "$main_pid"
  ) &
  killer_pid=$!
  disown "$killer_pid"
}

# on_child notices that the leash ended. After the command started that is
# said; before it, the reason is told once, by classify, when the main
# connection has ended too.
on_child() {
  if [ -n "$finishing" ] || [ -z "$leash_pid" ] || [ -n "$leash_lost" ]; then
    return
  fi
  kill -0 "$leash_pid" 2>/dev/null && return
  leash_lost=1
  [ -n "$started" ] && say 'connection lost'
  [ -n "$main_pid" ] && arm_killer
}

# end_leash stops the heartbeat and closes the leash, which makes the remote
# side clean up, and waits for the leash's ssh to end.
end_leash() {
  [ -n "$beat_pid" ] && kill -KILL "$beat_pid" 2>/dev/null
  beat_pid=
  exec 6>&- 3>&-
  leash_open=
  local i
  if [ -n "$leash_pid" ]; then
    for ((i = 0; i < 100; i++)); do
      kill -0 "$leash_pid" 2>/dev/null || break
      pause 0.1
    done
    kill -KILL "$leash_pid" 2>/dev/null
    leash_pid=
  fi
}

# finish ends everything and removes the command's folder. It runs on every
# exit.
finish() {
  finishing=1
  [ -n "$killer_pid" ] && kill -KILL "$killer_pid" 2>/dev/null
  [ -n "$main_pid" ] && kill -KILL "$main_pid" 2>/dev/null
  end_leash
  rm -rf -- "$dir"
}

trap '' PIPE
trap 'on_signal INT' INT
trap 'on_signal TERM' TERM HUP
trap on_child CHLD
trap finish EXIT

exec 5<&0 0</dev/null
leash_text=$(<"$run/leash.sh")
main_text=$(<"$run/main.sh")
check='command -v bash >/dev/null 2>&1 && command -v setsid >/dev/null 2>&1 && command -v timeout >/dev/null 2>&1 || { echo "remote-run: bash, setsid, and timeout are needed on the remote machine" >&2; exit 127; }; '
leash_cmd="${check}setsid -w bash -c $(quote "$leash_text") remote-leash $id"
main_cmd="${check}bash -c $(quote "$main_text") remote-main $id"

mkfifo -m 600 "$dir/leash" "$dir/out" "$dir/beat" "$dir/idle" || { say 'cannot connect'; exit 255; }

# The heartbeat's pipe is opened for writing before anything is forked, so
# no moment exists where a heartbeat waits for a writer that was killed. Only
# this script keeps fd 6 open: every child below closes it.
exec 6<>"$dir/beat"

# The leash. Its output is of no use and must not keep our caller's pipes open.
(
  exec >/dev/null 2>&1 3>&- 5<&- 6>&- 7>&-
  trap '' INT TERM HUP
  trap - PIPE
  exec ssh -F "$run/config" -E "$dir/leash.log" -- "$alias" "$leash_cmd" <"$dir/leash"
) &
leash_pid=$!
disown "$leash_pid"
exec 3>"$dir/leash"
leash_open=1

size=$(wc -c <"$dir/payload" 6>&-)
{ printf '%s\n' "$((size))"; cat -- "$dir/payload"; } >&3 6>&-
rm -f -- "$dir/payload"

# The heartbeat. Its input is a pipe whose only write end is fd 6 of this
# script: a read that times out means "send a beat", and the end of the
# input means this script is gone, so it stops at once and the leash ends.
(
  exec >/dev/null 2>&1 4>&- 5>&- 6>&- 7>&-
  trap '' INT TERM HUP
  while :; do
    IFS= read -r -t 5 junk
    status=$?
    [ "$status" -eq 0 ] && continue
    [ "$status" -gt 128 ] || exit 0
    printf 'beat\n' >&3 || exit 0
  done
) <"$dir/beat" &
beat_pid=$!
disown "$beat_pid"

# The main connection. Its stdout goes through a pipe we read first, to drop
# whatever the remote shell prints before the command starts.
(
  exec 3>&- 6>&-
  trap '' INT TERM HUP
  trap - PIPE
  exec ssh -F "$run/config" -E "$dir/main.log" -- "$alias" "$main_cmd" <&5 5<&- >"$dir/out" 2>&7 7>&-
) &
main_pid=$!
exec 4<"$dir/out" 5<&-
[ -n "$leash_lost" ] && arm_killer

# Read the start marker. Each read is bounded, so output without a newline
# cannot grow this script, and the whole wait has a limit. The marker begins
# a line (the remote side prints a newline first), so it is recognised after
# any amount of unterminated output.
started=
timed_out=
part=
began=$SECONDS
while :; do
  if [ "$((SECONDS - began))" -ge "$start_limit" ]; then
    timed_out=1
    break
  fi
  IFS= read -r -n 4096 -t 5 line <&4
  status=$?
  if [ "$status" -gt 128 ] || { [ "$status" -eq 0 ] && [ "${#line}" -ge 4096 ]; }; then
    part=${part}${line}
    part=${part:0:128}
    continue
  fi
  [ "$status" -eq 0 ] || break
  full=${part}${line}
  part=
  if [ "$full" = "$marker" ]; then
    started=1
    break
  fi
done

if [ -n "$started" ]; then
  [ -n "$pending" ] && forward "$pending"
  (
    exec 3>&- 6>&- 7>&-
    trap '' INT TERM HUP
    trap - PIPE
    exec cat <&4 4<&-
  ) &
  cat_pid=$!
fi
exec 4<&-
[ -n "$timed_out" ] && kill -KILL "$main_pid" 2>/dev/null

rc=
while :; do
  wait "$main_pid"
  rc=$?
  kill -0 "$main_pid" 2>/dev/null || break
done
if [ "$rc" -gt 128 ]; then
  wait "$main_pid" 2>/dev/null
  again=$?
  [ "$again" -ne 127 ] && rc=$again
fi
while [ -n "$cat_pid" ] && kill -0 "$cat_pid" 2>/dev/null; do
  wait "$cat_pid" 2>/dev/null
done
main_pid=

if [ -z "$started" ]; then
  if [ -z "$timed_out" ] && { [ "$rc" -eq 255 ] || [ -n "$leash_lost" ]; }; then
    end_leash
    classify
  else
    say 'the command did not start'
  fi
  exit 255
fi
if [ "$rc" -eq 255 ] && [ -z "$leash_lost" ] && [ -s "$dir/main.log" ]; then
  say 'connection lost'
fi
exit "$rc"
