#!/usr/bin/env bash
# Times birdcp, scp and rsync between this device and another of yours.
# Nothing is deleted on the other device: the last lines say what to remove.
set -euo pipefail
if [ $# -ne 2 ]; then
  echo "usage: $0 <birdcp device> <ssh host>" >&2
  echo "example: $0 desktop me@desktop.netbird.cloud" >&2
  exit 2
fi
device=${1%:} host=$2 runs=${RUNS:-3} remote=birdcp-benchmark-$$
ssh_options=(-o BatchMode=yes -o ControlMaster=no -o ControlPath=none)
data=$(mktemp -d)
trap 'rm -rf "$data"' EXIT
cd "$data"

# Random data, so no tool gains from compression.
mkdir large small
dd if=/dev/urandom of=large/file bs=1048576 count=256 2>/dev/null
for i in $(seq 1000); do dd if=/dev/urandom of="small/$i" bs=4096 count=1 2>/dev/null; done
ssh "${ssh_options[@]}" "$host" "mkdir $remote"

copy() { # tool folder run
  local to=$remote/$1-$2-$3
  case $1 in
    birdcp) birdcp -r "$2" "$device:" ;;
    scp) scp -q -r "${ssh_options[@]}" "$2" "$host:$to" ;;
    rsync) rsync -a -e "ssh ${ssh_options[*]}" "$2/" "$host:$to/" ;;
  esac > /dev/null
}

TIMEFORMAT=%R
printf '%-8s %-22s %s\n' tool copied "seconds, median of $runs (all runs)"
for folder in large small; do
  label='1 file of 256 MiB'
  [ "$folder" = small ] && label='1000 files of 4 KiB'
  for run in $(seq "$runs"); do
    for tool in birdcp scp rsync; do
      { time copy "$tool" "$folder" "$run" 2> "$data/error"; } 2>> "$data/$tool-$folder" ||
        { cat "$data/error" >&2; exit 1; }
    done
  done
  for tool in birdcp scp rsync; do
    median=$(sort -n "$data/$tool-$folder" | sed -n "$(((runs + 1) / 2))p")
    printf '%-8s %-22s %s (%s)\n' "$tool" "$label" "$median" "$(paste -s -d ' ' "$data/$tool-$folder")"
  done
done
echo
echo "To clean up on the other device, delete ~/$remote,"
echo "and the folders named large and small in its birdcp inbox."
