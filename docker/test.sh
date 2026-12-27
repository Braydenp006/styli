#!/bin/sh
set -eu

DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
TAG=$$
IMAGE=styli-test-$TAG
CTR=styli-test-$TAG
VOL=styli-test-$TAG
NOTE='made-up note for the docker persistence test'
LOG=$(mktemp)
trap 'exit 1' HUP INT TERM # runs the EXIT trap below

cleanup() {
    status=$?
    rm -f "$LOG"
    docker rm -f "$CTR" >/dev/null 2>&1 || true
    docker volume rm "$VOL" >/dev/null 2>&1 || true
    docker rmi "$IMAGE" >/dev/null 2>&1 || true
    exit "$status"
}
trap cleanup EXIT

fail() {
    echo "FAIL: $1" >&2
    docker logs "$CTR" >&2 2>&1 || true
    exit 1
}

start() {
    docker run -d --name "$CTR" --read-only --cap-drop ALL \
        --security-opt no-new-privileges --health-interval 2s \
        -p 127.0.0.1::7878 -v "$VOL":/data "$IMAGE" >/dev/null || fail "container start"
}

wait_healthy() {
    i=0
    while :; do
        if [ "$(docker inspect -f '{{.State.Health.Status}}' "$CTR")" = healthy ]; then
            return 0
        fi
        i=$((i + 1))
        if [ "$i" -gt 60 ]; then
            fail "container healthy within 60 seconds"
        fi
        sleep 1
    done
}

# 1. The image builds with --build-arg VERSION=test, and styli version prints "styli test".
if ! docker build -f "$DIR/Dockerfile" --build-arg VERSION=test -t "$IMAGE" "$DIR/../core" >"$LOG" 2>&1; then
    cat "$LOG" >&2
    fail "image builds with VERSION=test"
fi
case $(docker run --rm "$IMAGE" version) in
*styli\ test*) ;;
*) fail "styli version prints 'styli test'" ;;
esac
echo "ok image builds and 'styli version' prints 'styli test'"

# 2. The container becomes healthy within 60 seconds.
docker volume create "$VOL" >/dev/null || fail "volume create"
start
wait_healthy
echo "ok container becomes healthy within 60 seconds"

# 3. The host gets 200 with the atrium's Host header, 403 without it.
PORT=$(docker port "$CTR" 7878 | head -n 1 | sed 's/.*://')
code=$(curl -ks -o /dev/null -w '%{http_code}' -H 'Host: localhost:7878' "https://127.0.0.1:$PORT/")
[ "$code" = 200 ] || fail "curl with Host header gives 200 (got $code)"
code=$(curl -ks -o /dev/null -w '%{http_code}' "https://127.0.0.1:$PORT/")
[ "$code" = 403 ] || fail "curl without Host header gives 403 (got $code)"
echo "ok host gets 200 with the Host header, 403 without it"

# 4. The server runs as uid 10001, and the signin link is not empty.
[ "$(docker exec "$CTR" id -u)" = 10001 ] || fail "user id is 10001"
docker exec "$CTR" test -s /data/config/signin-link.txt || fail "signin-link.txt is not empty"
echo "ok runs as uid 10001 and signin-link.txt is not empty"

# 5. Notes and keys survive a restart on the same volume.
docker exec "$CTR" sh -c "echo '$NOTE' > /data/vault/Sample.md" || fail "write Sample.md"
KEY1=$(docker exec "$CTR" sha256sum /data/config/device.key | awk '{print $1}')
docker stop "$CTR" >/dev/null || fail "container stop"
[ "$(docker inspect -f '{{.State.ExitCode}}' "$CTR")" = 0 ] || fail "stopped container exits 0"
docker rm "$CTR" >/dev/null || fail "container remove"
start
wait_healthy
[ "$(docker exec "$CTR" cat /data/vault/Sample.md)" = "$NOTE" ] || fail "Sample.md survives the restart"
KEY2=$(docker exec "$CTR" sha256sum /data/config/device.key | awk '{print $1}')
[ "$KEY1" = "$KEY2" ] || fail "device.key checksum survives the restart"
echo "ok notes and device.key survive a restart on the same volume"
