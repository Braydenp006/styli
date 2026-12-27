# Styli in Docker

How to run the atrium (the server) in Docker. The apps are not in Docker; they pair with the atrium over your network. There is no published image yet, so it is built from the repo.

## Start it

From the repo's root:

```
docker compose -f docker/compose.yaml up -d --build
```

The log: the same with `logs atrium` instead of `up -d --build`.

## The first browser

This shows the sign-in link:

```
docker compose -f docker/compose.yaml exec atrium cat /data/config/signin-link.txt
```

The link works once, and runs out after 30 minutes. If it has, `docker compose -f docker/compose.yaml restart atrium` makes a new one. The browser warns about the certificate until the atrium's own is installed; the log says how.

The link uses the atrium's own name, `styli-….local`. The server's IP address or another name is refused until you add it with `--web-name`, in a `command:` like the one [below](#without-host-networking-docker-desktop-and-other-setups).

## Pair a device

Run `docker compose -f docker/compose.yaml exec atrium styli pair --config /data/config`, choose to join an atrium on the device, and type the words it shows.

## Ports

| Port | For |
| --- | --- |
| 7878, TCP | the web page (HTTPS) |
| 7879, TCP | syncing with paired devices |
| 5353, UDP | devices finding the atrium by themselves |

Keep them on your own network or a VPN; never open them to the internet.

## Without host networking (Docker Desktop and other setups)

The compose file uses host networking, because devices find the atrium by mDNS, and mDNS does not cross Docker's bridge. That is meant for Docker on Linux. Without it, for example on Docker Desktop, remove `network_mode: host`, publish the ports, and add a `command:` that repeats the image's default plus a name:

```yaml
    # network_mode: host
    ports:
      - "7878:7878"
      - "7879:7879"
    command: >
      serve --vault /data/vault --config /data/config --data /data/index --addr 0.0.0.0:7878 --web-name notes.example.com
```

`--web-name` is the name or address you open the page by; without it, the page answers "unexpected Host header". mDNS does not reach your devices either, so type the atrium's address on each one.

## Your data

Everything is in the volume `styli_styli-data`, mounted at `/data`:

- `vault`: your notes, with their history and trash.
- `config`: the atrium's keys. Keep it private.
- `index`: the search index; it is made again if it is gone.

`docker compose -f docker/compose.yaml down` keeps the volume. **With `down -v` it is deleted, notes and all.** Never add `-v` on a server with real notes.

To use a folder on the host instead of the volume, make it with `vault`, `config` and `index` inside, give it to user 10001 (`chown -R 10001:10001 /your/folder`), and mount it at `/data`.

## Backups

Stop the atrium, make the backup, start it again:

```
docker compose -f docker/compose.yaml stop atrium
docker run --rm -v styli_styli-data:/data:ro -v "$PWD":/backup alpine \
    tar czf /backup/styli-backup.tar.gz -C /data .
docker compose -f docker/compose.yaml start atrium
```

The backup holds the atrium's keys, so keep the file private.

## Updates

Back up first, then `git pull` and run the start command again. Do not run `styli update` in the container: the program is part of the image.

## Testing the image

`sh docker/test.sh` builds the image and runs in its own throwaway container and volume. On FreeBSD, run Styli in a jail instead; see [FREEBSD-SERVER.md](FREEBSD-SERVER.md).
