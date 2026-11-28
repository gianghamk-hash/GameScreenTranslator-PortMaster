#!/bin/bash
# PortMaster Launcher for GameScreenTranslator — Trimui Smart Pro S (Stock OS)

XDG_DATA_HOME=${XDG_DATA_HOME:-$HOME/.local/share}

if [ -d "/opt/system/Tools/PortMaster/" ]; then
  controlfolder="/opt/system/Tools/PortMaster"
elif [ -d "/opt/tools/PortMaster/" ]; then
  controlfolder="/opt/tools/PortMaster"
elif [ -d "$XDG_DATA_HOME/PortMaster/" ]; then
  controlfolder="$XDG_DATA_HOME/PortMaster"
elif [ -d "/mnt/SDCARD/Apps/PortMaster/PortMaster/" ]; then
  controlfolder="/mnt/SDCARD/Apps/PortMaster/PortMaster"
elif [ -d "/mnt/SDCARD/Data/ports/PortMaster/" ]; then
  controlfolder="/mnt/SDCARD/Data/ports/PortMaster"
else
  controlfolder="/roms/ports/PortMaster"
fi

[ -f "$controlfolder/control.txt" ] && source "$controlfolder/control.txt"
[ -f "${controlfolder}/mod_${CFW_NAME}.txt" ] && source "${controlfolder}/mod_${CFW_NAME}.txt"

GAMEDIR="$(cd "$(dirname "$0")" && pwd)/gametranslator"
cd "$GAMEDIR" || exit 1

BIN="$GAMEDIR/gametranslator-bridge"
PIDFILE="$GAMEDIR/bridge.pid"
LOGFILE="$GAMEDIR/bridge.log"
CFGFILE="$GAMEDIR/config.json"

chmod +x "$BIN" 2>/dev/null

get_ip() {
  ip -4 addr show wlan0 2>/dev/null | awk '/inet / {print $2}' | cut -d/ -f1 | head -n1
}

is_running() {
  if [ -f "$PIDFILE" ]; then
    PID=$(cat "$PIDFILE")
    if [ -n "$PID" ] && kill -0 "$PID" 2>/dev/null; then
      return 0
    fi
  fi
  return 1
}

start_bridge() {
  if is_running; then
    return 0
  fi
  RUN_BIN="$BIN"
  chmod +x "$RUN_BIN" 2>/dev/null
  # Fallback nếu thẻ nhớ FAT32/exFAT trên Stock OS mount với cờ noexec
  if [ ! -x "$RUN_BIN" ]; then
    cp -f "$BIN" /tmp/gametranslator-bridge 2>/dev/null
    chmod +x /tmp/gametranslator-bridge 2>/dev/null
    RUN_BIN="/tmp/gametranslator-bridge"
  fi
  nohup "$RUN_BIN" -config "$CFGFILE" -font "$GAMEDIR/font.ttf" </dev/null > "$LOGFILE" 2>&1 &
  echo $! > "$PIDFILE"
  sleep 1
}

stop_bridge() {
  if [ -f "$PIDFILE" ]; then
    PID=$(cat "$PIDFILE")
    [ -n "$PID" ] && kill "$PID" 2>/dev/null
    rm -f "$PIDFILE"
  fi
  pkill -f "gametranslator-bridge" 2>/dev/null
}

patch_retroarch() {
  FOUND=0
  for RA_CFG in \
    "/mnt/SDCARD/RetroArch/.retroarch/retroarch.cfg" \
    "/mnt/SDCARD/RetroArch/retroarch.cfg" \
    "/userdata/system/configs/retroarch/retroarch.cfg" \
    "$HOME/.config/retroarch/retroarch.cfg"; do
    if [ -f "$RA_CFG" ]; then
      cp -f "$RA_CFG" "${RA_CFG}.bak" 2>/dev/null
      sed -i 's/\r$//' "$RA_CFG" 2>/dev/null
      if [ -s "$RA_CFG" ] && [ "$(tail -c1 "$RA_CFG" | wc -l)" -eq 0 ]; then
        echo "" >> "$RA_CFG"
      fi
      set_ra_key() {
        local key="$1" val="$2"
        if grep -q "^${key}[[:space:]]*=" "$RA_CFG"; then
          sed -i "s|^${key}[[:space:]]*=.*|${key} = \"${val}\"|" "$RA_CFG"
        else
          echo "${key} = \"${val}\"" >> "$RA_CFG"
        fi
      }
      set_ra_key "ai_service_enable" "true"
      set_ra_key "ai_service_mode" "0"
      set_ra_key "ai_service_url" "http://127.0.0.1:8765"
      set_ra_key "ai_service_pause" "true"
      set_ra_key "ai_service_source_lang" "0"
      FOUND=1
    fi
  done
  return $((1 - FOUND))
}

# Tự động khởi động Bridge & cấu hình RetroArch nếu là lần đầu mở
if [ ! -f "$GAMEDIR/.initialized" ]; then
  patch_retroarch
  touch "$GAMEDIR/.initialized"
fi

# Bật/Tắt nhanh hoặc hiện giao diện chọn bằng tay cầm (nếu có dialog)
if command -v dialog >/dev/null 2>&1; then
  [ -n "$GPTOKEYB" ] && $GPTOKEYB "dialog" -c "$GAMEDIR/controls.gptk" &
  while true; do
    IP=$(get_ip)
    [ -z "$IP" ] && IP="Chua co Wi-Fi"
    if is_running; then
      ST="DANG CHAY (http://${IP}:8765)"
      TOGGLE_LABEL="Tat dich nen (Stop)"
    else
      ST="DA TAT"
      TOGGLE_LABEL="Bat dich nen (Start)"
    fi

    CHOICE=$(dialog --clear --backtitle "GameScreenTranslator PortMaster (Trimui Smart Pro S)" \
      --title "Trang thai: $ST" \
      --menu "Dung D-Pad + A de chon:" 15 58 5 \
      1 "$TOGGLE_LABEL" \
      2 "Tu dong cau hinh RetroArch AI Service" \
      3 "Xem dia chi Web cai API Key tu dien thoai" \
      4 "Thoat ve Stock OS" 3>&1 1>&2 2>&3)

    case "$CHOICE" in
      1)
        if is_running; then stop_bridge; else start_bridge; fi
        ;;
      2)
        if patch_retroarch; then
          dialog --msgbox "Da cau hinh RetroArch AI Service thanh cong!\nTrong game bam phim tat AI Service (mac dinh trong RetroArch -> Input -> Hotkeys) de dich." 8 56
        else
          dialog --msgbox "Khong tim thay retroarch.cfg tu dong.\nHay vao RetroArch -> Settings -> AI Service:\n- Enable: ON\n- Mode: Image\n- URL: http://127.0.0.1:8765" 10 56
        fi
        ;;
      3)
        IP=$(get_ip)
        dialog --msgbox "Mo trinh duyet tren dien thoai (cung Wi-Fi) va truy cap:\n\n  http://${IP}:8765\n\nDe dan Gemini API Key hoac nhap file Backup JSON tu ban Android!" 10 56
        ;;
      *)
        break
        ;;
    esac
  done
  pkill -f "gptokeyb" 2>/dev/null
else
  # Fallback trên Stock OS (không có dialog): tự động toggle Bật/Tắt + hiện thông báo qua pm_message
  if is_running; then
    stop_bridge
    type pm_message >/dev/null 2>&1 && pm_message "GameScreenTranslator: DA TAT DICH NEN" && sleep 2
  else
    start_bridge
    IP=$(get_ip)
    [ -z "$IP" ] && IP="127.0.0.1"
    type pm_message >/dev/null 2>&1 && pm_message "DA BAT DICH NEN! Web UI: http://${IP}:8765" && sleep 3
  fi
fi

exit 0
