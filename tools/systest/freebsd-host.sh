#!/bin/bash
# Boots a real FreeBSD in a virtual machine and runs the checks in it. Run on a Linux machine with KVM, from the repo
# root, after out/fbsd holds the FreeBSD programs. Usage: freebsd-host.sh main|tests|jails|power|reader
set -u
part=$1; rel=${FREEBSD:-15.1-RELEASE}; w=$PWD/out/vm; mkdir -p $w
base=https://download.freebsd.org/releases
img=$(curl -fsSL $base/CI-IMAGES/$rel/amd64/Latest/ | grep -oE 'FreeBSD-[A-Za-z0-9.-]*BASIC-CI-[uz]fs\.raw\.xz' | head -1)
echo "image: $img"; [ -n "$img" ] || { curl -fsSL $base/CI-IMAGES/$rel/amd64/Latest/ | head -50; exit 1; }
curl -fsSL -o $w/os.raw.xz $base/CI-IMAGES/$rel/amd64/Latest/$img
curl -fsSL $base/CI-IMAGES/$rel/amd64/Latest/CHECKSUM.SHA512 | grep -F "($img)" | awk -v f=$w/os.raw.xz '{print $NF"  "f}' | sha512sum -c - || exit 1
xz -d -T0 $w/os.raw.xz; truncate -s 24G $w/os.raw; truncate -s 24G $w/tank.raw
boot() {
  qemu-system-x86_64 -enable-kvm -cpu host -smp 4 -m 10G -display none -serial file:$w/console.log -monitor none \
    -drive file=$w/os.raw,format=raw,if=virtio -drive file=$w/tank.raw,format=raw,if=virtio \
    -nic user,model=virtio-net-pci,hostfwd=tcp:127.0.0.1:2222-:22 & vm=$!
}
o="-p 2222 -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -o ConnectTimeout=5 -o ServerAliveInterval=10"
sshv() { ssh $o -o PreferredAuthentications=none,password -o NumberOfPasswordPrompts=0 root@127.0.0.1 "$@"; }
up() { for k in $(seq 90); do sshv true 2>/dev/null && return; sleep 2; done; echo "the VM did not come up"; tail -60 $w/console.log; exit 1; }
boot; up
sshv 'uname -a; freebsd-version; sysctl hw.ncpu hw.physmem'
sshv 'sysrc zfs_enable=YES fsck_y_enable=YES; service zfs start; df -h /; zpool create -O compression=lz4 -O atime=off tank /dev/vtbd1 && zfs create -o quota=900m tank/small && zfs create tank/run && chown 7777 /tank/run /tank/small'
# The programs and the user live on the image's own disk, which a power cut may take back: put there after every boot.
deploy() {
  sshv 'zpool list tank >/dev/null 2>&1 || zpool import -f tank' # the list of pools is on that disk too
  tar -C out/fbsd -cf - . | sshv 'mkdir -p /t && tar -xpf - -C /t && chmod -R a+rX /t'
  sshv 'id styli >/dev/null 2>&1 || pw useradd styli -u 7777 -s /bin/sh -d /tank/run'
}
deploy
sshv "sh /t/freebsd-vm.sh $part"; rc=$?
case $part in
jails)
  echo "== the server restarts"; sshv 'shutdown -r now'; sleep 15; up
  sshv '/t/systest jail -phase check -dir /tank/jails && sh /t/freebsd-vm.sh rollback' || rc=1 ;;
power)
  for i in 1 2 3 4; do
    d=/tank/run/power$i
    ssh $o -o PreferredAuthentications=none root@127.0.0.1 "su -l styli -c '/t/systest writer -styli /t/styli-a -dir $d'" > $w/acks$i 2>$w/err$i &
    s=$!; sleep $((9 + 4*i)); sshv "echo control > $d.control && fsync $d.control; ls $d/vault"; sleep 1
    # 1 and 2: the machine is gone at once. 3 and 4: the kernel stops at once, nothing written out.
    if [ $i -le 2 ]; then kill -9 $vm; wait $vm 2>/dev/null; else sshv 'nohup reboot -nq >/dev/null 2>&1 &'; sleep 6; fi
    kill $s 2>/dev/null
    echo "== power cut $i, after $(grep -c ^ACK $w/acks$i) confirmed saves"; [ $i -le 2 ] && boot; up; deploy
    tail -3 $w/err$i; sshv "cat $d.control; ls -la $d $d/vault | head -20"
    sshv 'zpool status -x'
    sshv "/t/systest verify -dir $d" < $w/acks$i || rc=1
    sshv "su -l styli -c 'timeout 5 /t/styli-a serve --vault $d/vault --config $d/config --data $d/data --no-announce --sync-addr :7979'" 2>&1 | grep -v 'sign in' | tail -4
  done ;;
esac
sshv 'shutdown -p now'; sleep 8; kill $vm 2>/dev/null
exit $rc
