# Styli on a FreeBSD server

How to run the atrium on FreeBSD, in a jail or straight on the server. Tested on FreeBSD 15.1 (amd64) with the notes on ZFS, in a VNET jail with its own address. Every command runs as root, inside the jail if you use one.

The atrium holds the only full copy of your notes, so set up the backups below before you move your real notes in.

## 1. The program

Build it on any computer with Go, from the repo:

```
make cross        # makes out/cross-freebsd
```

Or download `styli-server` from a "Release builds" run on GitHub's Actions page and use the file that ends in `freebsd-amd64`. Copy it to the server, then:

```
install -m 0755 cross-freebsd /usr/local/bin/styli
styli version
```

## 2. The folders and the user

With ZFS, give Styli a dataset of its own, so one snapshot covers all of it (change `tank` to your pool):

```
zfs create -o mountpoint=/var/db/styli tank/styli
```

For a jail, create it on the host and mount it at the jail's `/var/db/styli`. Without ZFS, use `mkdir /var/db/styli`. Then:

```
pw useradd styli -d /var/db/styli -s /usr/sbin/nologin
chown styli:styli /var/db/styli
```

Styli makes three folders in it:

- `vault`: your notes, with their history and trash.
- `config`: the atrium's keys. Keep it private.
- `index`: the search index. Styli makes it again if it is gone.

## 3. Start it

```
install -m 0555 tools/freebsd/styli /usr/local/etc/rc.d/styli
service styli enable
service styli start
```

It starts with the server and again 5 seconds after a crash. Its settings are at the top of the script. For example, to add a name you reach it by:

```
sysrc styli_args="--addr 0.0.0.0:7878 --web-name notes.example.com"
service styli restart
```

The log is `/var/log/styli.log`. To keep it small, put this line in `/usr/local/etc/newsyslog.conf.d/styli.conf`:

```
/var/log/styli.log  styli:styli  600  5  1000  *  JC  /var/run/styli.pid
```

## 4. The first browser and devices

- **The first browser:** `cat /var/db/styli/config/signin-link.txt` shows a link that works once, for 30 minutes. If it has run out, `service styli restart` makes a new one. The browser warns about the certificate until you install the atrium's own, which the log tells you how to do and check.
- **A phone, tablet or computer:** run `styli pair --config /var/db/styli/config`, choose to join an atrium on the device, and type the words it shows.

| Port | For |
| --- | --- |
| 7878, TCP | the web page (HTTPS) |
| 7879, TCP | syncing with paired devices |
| 5353, UDP | devices finding the atrium by themselves, on the same network only |

From another network or over a VPN, type the atrium's address on the device instead.

## 5. A reader in another jail (optional)

If `llama-server` runs in a jail of its own, open Settings, AI, and give its address as the reader address, such as `http://10.0.0.5:8080/v1`. A page may take up to 10 minutes; a slower reader needs a smaller model.

## 6. Your own reverse proxy (optional)

Styli works without one. If you already run a proxy, set it up yourself with these points in mind. The example is for nginx, with Styli at `10.0.0.2` and the name `notes.example.com`:

```nginx
# In http { }: Styli knows its page as notes.example.com:7878. Only that page's own address is changed here, so
# Styli still refuses requests that come from other sites.
map $http_origin $styli_origin {
    default                       $http_origin;
    "https://notes.example.com"   "https://notes.example.com:7878";
}

server {
    listen 443 ssl;
    listen 7878 ssl;   # the sign-in links Styli makes use this port
    server_name notes.example.com;
    ssl_certificate     /path/to/fullchain.pem;
    ssl_certificate_key /path/to/privkey.pem;
    client_max_body_size 0;

    location / {
        proxy_pass https://10.0.0.2:7878;
        proxy_set_header Host notes.example.com:7878;
        proxy_set_header Origin $styli_origin;
        proxy_read_timeout 10m;
    }
}
```

- Start Styli with `--web-name notes.example.com`, as in step 3. Without it, the page answers "unexpected Host header".
- Don't set `Origin` to one fixed value: that would switch off Styli's check that a request comes from its own page.
- Port 7879 can't go through this. Devices prove who they are on that connection, so let them reach the atrium directly.

## Backups

Back up all of `/var/db/styli` (the `index` folder can be left out). The notes are in `vault`, and paired devices trust the keys in `config`.

- **Snapshot:** `zfs snapshot tank/styli@2027-01-31`. It is safe while Styli runs.
- **Another disk or machine:** a snapshot on the same disks is not a backup. Send it elsewhere, such as `zfs send tank/styli@2027-01-31 | ssh backup zfs receive pool/styli`.

To go back to a snapshot:

```
service styli stop
zfs rollback tank/styli@2027-01-31
service styli start
```

A note written after the snapshot stays on the devices that have it. The Atrium page then shows "Rollback detected" and asks whether to use the devices' versions or to roll the devices back too. Nothing is changed until you choose.

If the server is gone, put the backup in `/var/db/styli` on a new one, set the owner (`chown -R styli:styli /var/db/styli`) and start it. If only the `vault` folder is left, see `docs/ATRIUM-HANDOVER.md`. Never run the old and the new one at the same time.

## Updates

```
zfs snapshot tank/styli@before-update
service styli stop
install -m 0755 cross-freebsd /usr/local/bin/styli
service styli start
styli version
```

Devices still on the older version keep syncing. An older Styli may refuse folders that a newer one has used, so to go back, roll back to the snapshot as above and install the old program again.

## If something is wrong

- **Read the log first:** `tail /var/log/styli.log`.
- **It won't start:** the disk may be full. Styli needs some room to start, and 512 MB free to take in what devices send.
- **Every signed-in browser is lost:** add `--new-browser-link` to `styli_args`, restart, use the link in `signin-link.txt`, then take it out again.
- **The web password is forgotten:** the same way, with `--clear-password`.
