#!/bin/sh
# Inside the FreeBSD VM, as root. See freebsd-host.sh.
export ASSUME_ALWAYS_YES=yes
j=/tank/jails
as() { su -l styli -c "$1"; }
case $1 in
main)
  as "/t/systest all -part 'main swap older' -styli /t/styli-a -new /t/styli-b -old /t/styli-0.1.0 -dir /tank/run/main" ; rc=$?
  as "/t/systest all -part disk -styli /t/styli-a -dir /tank/run/disk -small /tank/small" || rc=1
  exit $rc ;;
tests)
  cd /t/src/core && chown -R styli /t/src; mkdir /tank/run/tmp && chown styli /tank/run/tmp # on ZFS, as his notes are
  cat >/tmp/one <<'O'
p=$(grep "^$1 " /t/pkgs | cut -d" " -f2); s=$(date +%s)
su -l styli -c "cd /t/src/core/$p && TMPDIR=/tank/run/tmp /t/tests/$1.test -test.timeout 25m" >/tmp/$1.log 2>&1 && k=PASS || k=FAIL
echo "$k  $p  $(( $(date +%s) - s ))s"
O
  ls /t/tests | sed 's/\.test$//' | xargs -P 4 -n 1 sh /tmp/one | tee /tmp/all; [ $(wc -l < /tmp/all) = $(ls /t/tests | wc -l) ] || { echo "not every group ran"; exit 1; }
  for p in $(awk '/^FAIL/{print $2}' /tmp/all); do echo "=== $p"; tail -60 /tmp/$(grep " $p$" /t/pkgs | cut -d' ' -f1).log; done
  as "cd /t/src/core/internal/vault && TMPDIR=/tank/run/tmp /t/tests/vault.test -test.v -test.run TestBigNotebook; cd ../syncdev && TMPDIR=/tank/run/tmp /t/tests/syncdev.test -test.v -test.run TestInkMergeOfALargeNotebook" | grep -E 'took|: |---'
  ! grep -q ^FAIL /tmp/all ;;
jails)
  fetch -qo /tmp/base.txz https://download.freebsd.org/releases/amd64/$(freebsd-version -u | sed 's/-p[0-9]*$//')/base.txz || exit 1
  zfs create tank/jails
  sysrc cloned_interfaces=bridge0 ifconfig_bridge0="inet 10.77.0.1/24 up" jail_enable=YES >/dev/null
  service netif start bridge0
  cat >/etc/jail.conf <<'C'
exec.start = "/bin/sh /etc/rc"; exec.stop = "/bin/sh /etc/rc.shutdown jail"; exec.clean; mount.devfs;
host.hostname = $name; path = /tank/jails/$name; vnet; persist;
vnet.interface = "epair${n}b"; devfs_ruleset = 5;
exec.prestart = "ifconfig epair${n} create up", "ifconfig bridge0 addm epair${n}a up";
exec.poststop = "ifconfig epair${n}a destroy";
styli { $n = 2; }
laptop { $n = 3; }
C
  for x in styli:2 laptop:3; do
    n=${x%:*}; ip=${x#*:}
    zfs create $( [ $n = styli ] && echo -o mountpoint=$j/styli ) tank/jails/$n
    tar -xpf /tmp/base.txz -C $j/$n
    zfs create tank/jails/$n/data; zfs set mountpoint=$j/$n/var/db/styli tank/jails/$n/data
    install -m 0755 /t/styli-a $j/$n/usr/local/bin/styli 2>/dev/null || { mkdir -p $j/$n/usr/local/bin $j/$n/usr/local/etc/rc.d; install -m 0755 /t/styli-a $j/$n/usr/local/bin/styli; }
    mkdir -p $j/$n/usr/local/etc/rc.d; install -m 0555 /t/styli $j/$n/usr/local/etc/rc.d/styli
    pw -R $j/$n useradd styli -u 7777 -d /var/db/styli -s /usr/sbin/nologin; chown 7777 $j/$n/var/db/styli
    printf 'ifconfig_epair%sb="inet 10.77.0.%s/24"\ndefaultrouter="10.77.0.1"\nsendmail_enable="NONE"\nsyslogd_flags="-ss"\n' $ip $ip > $j/$n/etc/rc.conf
  done
  echo 'styli_args="--addr 0.0.0.0:7878 --web-name styli.test"' >> $j/styli/etc/rc.conf
  echo 'styli_args="--sync-addr :7879"' >> $j/laptop/etc/rc.conf # a device: no web page
  service jail start; jls
  service -j styli styli enable; service -j styli styli start; sleep 2; service -j styli styli status
  c=$j/styli/var/db/styli/config; l=$(tail -1 $c/signin-link.txt); service -j styli styli restart; sleep 3
  [ "$l" != "$(tail -1 $c/signin-link.txt)" ] && echo "PASS  a restart makes a new sign-in link" || echo "FAIL  the same sign-in link after a restart"
  /t/systest jail -phase pair -dir $j; rc=$?
  jexec styli tail -20 /var/log/styli.log | grep -v web:
  echo "== killed: does it come back by itself?"
  p=$(jexec styli pgrep -x styli); kill -9 $p; sleep 9; q=$(jexec styli pgrep -x styli); [ -n "$q" ] && [ "$q" != "$p" ] && echo "PASS  restarted after a crash" || { echo "FAIL  not restarted ($p, $q)"; rc=1; }
  echo "== nginx in front, on the usual port"
  pkg install -q nginx curl >/dev/null 2>&1; openssl req -x509 -newkey rsa:2048 -nodes -subj /CN=styli.test -keyout /tmp/k -out /tmp/c -days 9 2>/dev/null
  # The guide's own example, with this machine's names.
  { echo 'events {}'; echo 'http {'; awk '/^```nginx/{f=1;next} /^```/{f=0} f' /t/FREEBSD-SERVER.md; echo '}'; } |
    sed 's/notes.example.com/styli.test/g; s/10.0.0.2/10.77.0.2/; s#/path/to/fullchain.pem#/tmp/c#; s#/path/to/privkey.pem#/tmp/k#; s/listen \([0-9]*\) ssl/listen 10.77.0.1:\1 ssl/' > /tmp/ng.conf
  nginx -c /tmp/ng.conf; sleep 1; r="--resolve styli.test:443:10.77.0.1 --resolve styli.test:7878:10.77.0.1"
  try() { curl -sk $r -H 'Content-Type: application/json' -d '{"token":"x","name":"y"}' "$@"; }
  want() { case "$2" in *$3*) echo "PASS  $1" ;; *) echo "FAIL  $1: $2"; rc=1 ;; esac; }
  want "guide's proxy: the page on 443" "$(curl -sk $r -o /dev/null -w '%{http_code}' https://styli.test/)" 200
  want "guide's proxy: sign-in on 443" "$(try -H 'Origin: https://styli.test' https://styli.test/api/join)" bad_link
  want "guide's proxy: sign-in on 7878" "$(try -H 'Origin: https://styli.test:7878' https://styli.test:7878/api/join)" bad_link
  want "guide's proxy: another site is refused" "$(try -H 'Origin: https://evil.test' https://styli.test/api/join)" forbidden_origin
  echo "== the log is rotated"
  mkdir -p $j/styli/usr/local/etc/newsyslog.conf.d; grep '^/var/log/styli.log' /t/FREEBSD-SERVER.md > $j/styli/usr/local/etc/newsyslog.conf.d/styli.conf
  jexec styli newsyslog -F /var/log/styli.log; sleep 2; curl -sk $r -o /dev/null https://styli.test/after-rotation; sleep 1
  want "the new log is written to" "$(cat $j/styli/var/log/styli.log)" after-rotation; ls -l $j/styli/var/log/ | grep styli
  want "nothing of Styli's belongs to root" "[$(find $j/styli/var/db/styli -user root)]" "[]"
  exit $rc ;;
rollback)
  echo "== the vault's dataset goes back to a snapshot, as after restoring a backup"
  zfs snapshot tank/jails/styli/data@before
  printf 'written after the snapshot\n' > $j/laptop/var/db/styli/vault/Newer.md; chown 7777 $j/laptop/var/db/styli/vault/Newer.md
  for i in $(seq 60); do [ -f $j/styli/var/db/styli/vault/Newer.md ] && break; sleep 1; done
  [ -f $j/styli/var/db/styli/vault/Newer.md ] || { echo "FAIL  the note never synced"; exit 1; }
  sleep 3; service -j styli styli stop; zfs rollback tank/jails/styli/data@before; service -j styli styli start; sleep 75
  if grep -q 'after the snapshot' $j/laptop/var/db/styli/vault/Newer.md; then echo "PASS  the device kept the newer note"; else echo "FAIL  the device lost the newer note"; bad=1; fi
  [ -f $j/styli/var/db/styli/vault/Newer.md ] && echo "      the atrium has it back too" || echo "      the atrium does not have it yet: by design it asks on its Atrium page (Rollback detected)"
  jexec laptop tail -8 /var/log/styli.log; jexec styli grep -v web: /var/log/styli.log | tail -8
  echo "== a new server from a backup of the folder, without the index"
  d=$j/styli/var/db/styli; service -j styli styli stop; tar -C $d --exclude ./index -cf /tmp/backup.tar .; rm -rf $d/vault $d/config $d/index
  tar -C $d -xf /tmp/backup.tar; jexec styli chown -R styli:styli /var/db/styli; service -j styli styli start
  /t/systest jail -phase restored -dir $j || bad=1
  exit ${bad:-0} ;;
reader)
  pkg install -q llama-cpp || pkg search llama
  cd /tank; h=https://huggingface.co/ggml-org/SmolVLM-500M-Instruct-GGUF/resolve/main
  fetch -q $h/SmolVLM-500M-Instruct-Q8_0.gguf $h/mmproj-SmolVLM-500M-Instruct-Q8_0.gguf || exit 1
  llama-server --version 2>&1 | head -2
  daemon -f -o /tmp/llama.log llama-server -m SmolVLM-500M-Instruct-Q8_0.gguf --mmproj mmproj-SmolVLM-500M-Instruct-Q8_0.gguf --host 0.0.0.0 --port 8080 -c 4096 </dev/null >/dev/null 2>&1
  for i in $(seq 90); do fetch -qo /dev/null http://127.0.0.1:8080/health 2>/dev/null && break; sleep 2; done
  as "/t/systest all -part main -styli /t/styli-a -dir /tank/run/reader -reader http://127.0.0.1:8080/v1 -model smolvlm"; rc=$?
  grep -E "eval time|total time|image|slot" /tmp/llama.log | tail -20; exit $rc ;;
power) : ;; # done from outside
esac
