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
HOME=/root/desktop PATH=/root/desktop/bin:$PATH birdcp receive -no-notify 2> /tmp/receive.log &

cat > /root/env.sh <<'SH'
export HOME=/root/macbook PATH=/root/macbook/bin:$PATH
PS1='\[\e[1;35m\]❯\[\e[0m\] '
cd
clear
SH
mkdir -p /root/macbook/photos
for i in $(seq 40); do head -c 3500000 /dev/urandom > "/root/macbook/photos/$i.jpg"; done
head -c 318000 /dev/urandom > /root/macbook/report.pdf
echo hello > /root/macbook/notes.txt
# About the speed of a good home connection, so the progress is visible.
tc qdisc add dev lo root tbf rate 280mbit burst 512k latency 200ms
sleep 2
