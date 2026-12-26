#!/bin/sh
# Prepares the recording: a "desktop" that receives and a "macbook" that sends,
# both in one container. Only the netbird command is fake; the copies are real.
set -eu

device() { # home, name, address
  mkdir -p "$1/bin" "$1/.config/birdcp"
  cat > "$1/bin/netbird" <<SH
#!/bin/sh
cat <<'JSON'
{"daemonStatus":"Connected","netbirdIp":"$3/8","management":{"url":"https://nb.example","connected":true},"peers":{"details":[
{"fqdn":"laptop.nb.example","netbirdIp":"127.0.0.3","status":"Connecting"},
{"fqdn":"macbook.nb.example","netbirdIp":"127.0.0.1","status":"Connected"},
{"fqdn":"desktop.nb.example","netbirdIp":"127.0.0.2","status":"Connected"}]}}
JSON
SH
  chmod +x "$1/bin/netbird"
  cat > "$1/.config/birdcp/devices.json" <<'JSON'
{"owner":"ada@example.com","userId":"u1","managementUrl":"https://nb.example","createdAt":"2026-01-01T00:00:00Z","devices":[
{"name":"desktop","ip":"127.0.0.2","os":"Arch Linux"},
{"name":"laptop","ip":"127.0.0.3","os":"Ubuntu"},
{"name":"macbook","ip":"127.0.0.1","os":"Darwin"},
{"name":"phone","ip":"127.0.0.4","os":"iOS"}]}
JSON
}

device /root/desktop desktop 127.0.0.2
device /root/macbook macbook 127.0.0.1
for name in desktop macbook; do
  HOME=/root/$name PATH=/root/$name/bin:$PATH birdcp receive -no-notify -no-update-check 2> /tmp/$name.log &
done

cat > /root/shell.sh <<'SH'
export HOME=/root/$1 PATH=/root/$1/bin:$PATH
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
for i in $(seq 30); do head -c 3500000 /dev/urandom > "/root/macbook/photos/$i.jpg"; done
mkdir -p /root/macbook/notes
for i in $(seq 214); do head -c 9000 /dev/urandom > "/root/macbook/notes/$i.md"; done
# About the speed of a good home connection, so the progress is visible.
tc qdisc add dev lo root tbf rate 280mbit burst 512k latency 200ms
sleep 2
