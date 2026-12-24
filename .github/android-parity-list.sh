# Which screens to photograph now (edited as the work goes).
W=$(adb shell wm size | tail -1 | sed 's/.*: //; s/x.*//' | tr -d '\r'); H=$(adb shell wm size | tail -1 | sed 's/.*x//' | tr -d '\r')
at() { echo "$((W * $1 / 1000)) $((H * $2 / 1000))"; }
all() {
  i=0
  for t in tabularium nexus audire trash settings; do shot "$1-$t" 9 "--ei styliTab $i"; i=$((i+1)); done
}
case $name in
  phone)
    all light
    shot light-panel 9 "--ez styliPanel true"
    shot light-canvas 14 "--ez styliNote true"
    shot light-newfile 9 "--ei styliTab 4" "input swipe $(at 130 945) $(at 130 945) 900" "input tap $(at 730 887)"
    shot light-note-folders 14 "--ez styliNote true" "input tap $(at 82 870)"
    shot light-note-menu 14 "--ez styliNote true" "input tap $(at 935 83)"
    shot light-look 9 "--ei styliTab 4" "input tap $(at 400 307)"
    shot light-send-folders 9 "--es styliSendState picker" "input tap $(at 25 740)"
    shot light-audire-open 9 "--ei styliTab 2 --ez styliAudireOpen true"
    shot light-hold 9 "--ei styliTab 1" "input swipe $(at 110 945) $(at 110 945) 900"
    shot light-hold-trash 9 "--ei styliTab 1" "input swipe $(at 690 945) $(at 690 945) 900"
    shot light-plus 9 "--ei styliTab 0" "input tap $(at 780 107)"
    shot light-dialog 9 "--ei styliTab 0" "input tap $(at 780 107)" "input tap $(at 424 218)"
    shot light-send 9 "--es styliSendState picker"
    shot light-send-confirm 9 "--es styliSendState confirm"
    s cmd uimode night yes; sleep 3
    all dark
    shot dark-canvas 14 "--ez styliNote true"
    ;;
  tablet)
    all light
    shot light-canvas 16 "--ez styliNote true"
    shot light-send 9 "--es styliSendState picker"
    shot light-look 9 "--ei styliTab 4" "input tap $(at 170 313)"
    s settings put system user_rotation 1; sleep 5
    all turned
    shot turned-canvas 16 "--ez styliNote true"
    ;;
  fold)
    adb emu unfold; sleep 5
    all inner
    shot inner-panel 9 "--ez styliPanel true"
    shot inner-canvas 16 "--ez styliNote true"
    adb emu fold; sleep 5
    all outer
    ;;
esac
