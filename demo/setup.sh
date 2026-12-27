#!/bin/sh
# Prepares a recording: a "macbook", a "desktop" and a "laptop" in one container,
# each with its own home, address and clipboard. Copies, clipboard and sync are
# real. The netbird command is fake, and pbcopy and wl-paste call xclip.
set -eu

device() { # home, name, address, display
  mkdir -p "$1/bin" "$1/.config/birdcp"
  cat > "$1/bin/netbird" <<SH
#!/bin/sh
cat <<'JSON'
{"daemonStatus":"Connected","netbirdIp":"$3/8","management":{"url":"https://nb.example","connected":true},"peers":{"details":[
{"fqdn":"laptop.nb.example","netbirdIp":"127.0.0.3","status":"Connected"},
{"fqdn":"macbook.nb.example","netbirdIp":"127.0.0.1","status":"Connected"},
{"fqdn":"desktop.nb.example","netbirdIp":"127.0.0.2","status":"Connected"}]}}
JSON
SH
  printf '#!/bin/sh\nexec xclip -selection clipboard -in > /dev/null 2>&1\n' > "$1/bin/pbcopy"
  printf '#!/bin/sh\nexec xclip -selection clipboard -out\n' > "$1/bin/wl-paste"
  chmod +x "$1/bin/"*
  echo "export HOME=$1 PATH=$1/bin:\$PATH DISPLAY=:$4" > "$1/env"
  Xvfb ":$4" -screen 0 640x480x8 2> /dev/null &
  cat > "$1/.config/birdcp/devices.json" <<'JSON'
{"owner":"ada@example.com","userId":"u1","managementUrl":"https://nb.example","createdAt":"2026-01-01T00:00:00Z","devices":[
{"name":"desktop","ip":"127.0.0.2","os":"Arch Linux"},
{"name":"laptop","ip":"127.0.0.3","os":"Ubuntu"},
{"name":"macbook","ip":"127.0.0.1","os":"Darwin"},
{"name":"phone","ip":"127.0.0.4","os":"iOS"}]}
JSON
}

device /root/macbook macbook 127.0.0.1 1
device /root/desktop desktop 127.0.0.2 2
device /root/laptop laptop 127.0.0.3 3
sleep 1
for name in macbook desktop laptop; do
  (. "/root/$name/env"; exec birdcp receive -no-notify -no-update-check 2> "/tmp/$name.log") &
done

cat > /root/shell.sh <<'SH'
. "/root/$1/env"
PS1='\[\e[1;35m\]❯\[\e[0m\] '
cd
clear
SH
# One window for each device, and Ctrl+G to go from one to the other.
cat > /root/.tmux.conf <<'TMUX'
set -g status off
set -g default-terminal tmux-256color
set -ga terminal-overrides ",*:Tc"
set -g pane-border-status top
set -g pane-border-lines heavy
set -g pane-border-format " #[bold]#{?#{==:#{pane_index},0},macbook,desktop} "
set -g pane-border-style fg=colour240
set -g pane-active-border-style fg=colour183
bind -n C-g select-pane -t :.+
TMUX
cat > /root/demo.sh <<'SH'
export LC_ALL=C.UTF-8
tmux -u -f /root/.tmux.conf new-session -d -x "$(tput cols)" -y "$(tput lines)" "bash --rcfile <(echo '. /root/shell.sh macbook')"
tmux split-window -v -l 45% "bash --rcfile <(echo '. /root/shell.sh desktop')"
tmux select-pane -t 0
exec tmux -u attach
SH
mkdir -p /root/macbook/photos
for i in $(seq 30); do head -c 1800000 /dev/urandom > "/root/macbook/photos/$i.jpg"; done
mkdir -p /root/macbook/notes
for i in $(seq 214); do head -c 9000 /dev/urandom > "/root/macbook/notes/$i.md"; done
# About the speed of a good home connection, so the progress is visible.
tc qdisc add dev lo root tbf rate 280mbit burst 512k latency 200ms
sleep 2

# The second recording starts with the folder in sync.
if [ "${1:-}" = sync ]; then
  printf 'buy milk\ncall Ada\n' > /root/macbook/notes/todo.md
  (. /root/macbook/env; cd; birdcp sync notes desktop: < /dev/null)
  (. /root/desktop/env; cd; birdcp sync accept -all < /dev/null)
  (. /root/macbook/env; cd; birdcp sync -wait 1m notes desktop: < /dev/null)
fi
