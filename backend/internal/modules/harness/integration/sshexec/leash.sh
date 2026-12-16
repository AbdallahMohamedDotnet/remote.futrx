#!/bin/bash
# leash.sh runs on the remote machine, detached from the shell ssh started it
# in (setsid), so a server that kills only that shell cannot stop the
# cleanup. Argument: the command's ID. Its input is the leash: first
# "<size>\n" and the payload, then heartbeat lines and the words INT and TERM.
# When the input ends, or nothing arrives for 45 seconds (the time ssh itself
# allows a silent connection), the command's process group is stopped and its
# folder removed.
umask 077
trap '' HUP PIPE
id=$1
case $id in
  '' | *[!0-9a-f]*) exit 1 ;;
esac
dir=/tmp/remote-ssh-$id

# stop renames the folder first, so a command that has not registered its
# group yet can no longer start, then ends the group: TERM, up to 3 seconds,
# KILL.
stop() {
  local dead=$dir.dead g i
  mv -- "$dir" "$dead" 2>/dev/null || return 0
  if read -r g 2>/dev/null <"$dead/group" && [[ $g =~ ^[0-9]+$ ]] && [ "$g" -gt 1 ]; then
    kill -TERM -- "-$g" 2>/dev/null
    for ((i = 0; i < 30; i++)); do
      kill -0 -- "-$g" 2>/dev/null || break
      sleep 0.1
    done
    kill -KILL -- "-$g" 2>/dev/null
  fi
  rm -rf -- "$dead"
}

# signal passes INT or TERM to the command's group, once it has one.
signal() {
  local g
  if read -r g 2>/dev/null <"$dir/group" && [[ $g =~ ^[0-9]+$ ]] && [ "$g" -gt 1 ]; then
    kill -"$1" -- "-$g" 2>/dev/null
  fi
}

mkdir -m 700 -- "$dir" || exit 1
if ! IFS= read -r -t 30 size || [[ ! $size =~ ^[0-9]+$ ]]; then
  stop
  exit 1
fi
timeout 60 head -c "$size" >"$dir/payload.tmp"
if [ "$(wc -c <"$dir/payload.tmp")" -ne "$size" ]; then
  stop
  exit 1
fi
mv -- "$dir/payload.tmp" "$dir/payload"

while IFS= read -r -t 45 line; do
  case $line in
    INT | TERM) signal "$line" ;;
  esac
done
stop
