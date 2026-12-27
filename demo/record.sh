#!/bin/sh
# Records demo/demo.gif and demo/sync.gif, each in a new container.
set -eu
cd "$(dirname "$0")/.."
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o dist/demo/birdcp ./cmd/birdcp
[ $# -gt 0 ] || set -- demo sync
for name do
  docker run --rm --platform linux/amd64 --cap-add NET_ADMIN -v "$PWD:/src" -w /src --entrypoint sh ghcr.io/charmbracelet/vhs:v2.0.1 -c "
    set -e; apt-get -qq update; apt-get -qq install -y iproute2 curl tmux xvfb xclip > /dev/null
    curl -fsSL https://github.com/syncthing/syncthing/releases/download/v2.2.0/syncthing-linux-amd64-v2.2.0.tar.gz -o /tmp/s.tgz
    echo \"7482a95771c7ac7adf1b59dd1c471ca11ab54387c35557a209d09a7b363dcda4  /tmp/s.tgz\" | sha256sum -c -
    tar xzf /tmp/s.tgz -C /usr/local/bin --strip-components=1 syncthing-linux-amd64-v2.2.0/syncthing
    cp dist/demo/birdcp /usr/local/bin/
    sh demo/setup.sh $name
    vhs demo/$name.tape
    chown $(id -u):$(id -g) demo/$name.gif"
done
