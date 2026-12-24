#!/bin/bash
# TEMPORARY (branch android-parity): photographs the app on one emulator and prints small pictures into the log.
set -u
name=$1; device=$2; apk=$3
img="system-images;android-35;google_apis;x86_64"
sdkmanager "$img" emulator platform-tools >/dev/null
echo no | avdmanager create avd -n "$name" -k "$img" -d "$device" --force
"$ANDROID_HOME/emulator/emulator" -avd "$name" -no-window -no-audio -no-boot-anim -no-snapshot -gpu swiftshader_indirect >/dev/null 2>&1 &
adb wait-for-device
until [ "$(adb shell getprop sys.boot_completed | tr -d '\r')" = 1 ]; do sleep 5; done
sleep 15
s() { adb shell "$@" >/dev/null 2>&1 || true; }
s svc power stayon true
for k in window_animation_scale transition_animation_scale animator_duration_scale; do s settings put global $k 0; done
s input keyevent KEYCODE_WAKEUP; s wm dismiss-keyguard
adb install -r -g "$apk"
s appops set app.styli.ink MANAGE_EXTERNAL_STORAGE allow
s settings put system accelerometer_rotation 0
s settings put global sysui_demo_allowed 1
s settings put secure immersive_mode_confirmations confirmed
for a in "enter" "clock -e hhmm 0941" "battery -e level 100 -e plugged false" "network -e wifi show -e level 4" "notifications -e visible false"; do s "am broadcast -a com.android.systemui.demo -e command $a"; done
python3 -m pip install --quiet --break-system-packages pillow >/dev/null 2>&1
mkdir -p out
png() {
  ids=$(adb shell dumpsys SurfaceFlinger --display-id 2>/dev/null | sed -n 's/^Display \([0-9]*\).*/\1/p' | tr -d '\r')
  if [ "$(echo "$ids" | grep -c .)" -le 1 ]; then adb exec-out screencap -p > "$1"; return; fi
  best=0
  for id in $ids; do
    adb exec-out screencap -d "$id" -p > "$1.try" || continue
    z=$(stat -c %s "$1.try"); [ "$z" -gt "$best" ] && { best=$z; mv "$1.try" "$1"; }
  done
}
# shot NAME WAIT "am extras" ["adb shell command" ...]
shot() {
  n="$name-$1"; wait=$2; extra=$3; shift 3
  comp=app.styli.ink/.MainActivity
  case "$extra" in *styliSend*) comp=app.styli.ink/.SendNoteActivity;; esac
  s am force-stop app.styli.ink
  adb shell am start -W -S -n $comp --ez styliShots true $extra >/dev/null 2>&1
  sleep "$wait"
  if adb logcat -d -b crash | grep -q "app.styli"; then echo "::error::$n crashed"; adb logcat -d -b crash | tail -40; adb logcat -c -b crash; fi
  for c in "$@"; do eval "adb shell $c" >/dev/null 2>&1; sleep 2; done
  png "out/$n.png"
  python3 -c 'import sys; from PIL import Image; i = Image.open(sys.argv[1]).convert("RGB"); i.thumbnail((1000, 1000)); i.save(sys.argv[2], quality=62)' "out/$n.png" "out/$n.jpg" || return
  echo "STYLI-SHOT-BEGIN $n"; base64 -w 1000 "out/$n.jpg"; echo "STYLI-SHOT-END $n"
}
. "$(dirname "$0")/android-parity-list.sh"
adb emu kill
