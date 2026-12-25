#!/bin/sh
# Records demo/demo.gif in a container.
set -eu
cd "$(dirname "$0")/.."
CGO_ENABLED=0 GOOS=linux go build -trimpath -o dist/demo/birdcp ./cmd/birdcp
docker run --rm --cap-add NET_ADMIN -v "$PWD:/src" -w /src --entrypoint sh ghcr.io/charmbracelet/vhs:v2.0.1 -c "
  set -e; apt-get -qq update; apt-get -qq install -y iproute2 > /dev/null
  cp dist/demo/birdcp /usr/local/bin/ && sh demo/setup.sh && vhs demo/demo.tape
  chown $(id -u):$(id -g) demo/demo.gif"
