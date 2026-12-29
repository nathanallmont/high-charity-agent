#!/bin/sh
# Installs, updates or removes the High Charity Packet Collection Agent on a Raspberry Pi or Linux PC.
set -eu

NAME=high-charity-agent
FROM=https://github.com/nathanallmont/$NAME/releases/latest/download
PROGRAM=/usr/local/bin/$NAME
SERVICE=/etc/systemd/system/$NAME.service
DATA=/var/lib/$NAME
WINDOW=http://127.0.0.1:8462

say() { printf '%s\n' "$*"; }
stop() { say "$*" >&2; exit 1; }

remove() {
  systemctl disable --now $NAME 2>/dev/null || true
  rm -f "$SERVICE" "$PROGRAM"
  systemctl daemon-reload
  rm -rf "$DATA"
  if id $NAME >/dev/null 2>&1; then userdel $NAME; fi
  say "Removed, with your key and anything unsent."
}

which_file() {
  case "$(uname -m)" in
    x86_64) echo $NAME-linux ;;
    aarch64 | arm64) echo $NAME-pi-64bit ;;
    armv6l | armv7l) echo $NAME-pi-32bit ;;
    *) return 1 ;;
  esac
}

download() {
  say "Downloading the agent..."
  curl -fsSL --retry 3 -o "$tmp/$file" "$FROM/$file" || stop "It could not be downloaded. Check your internet, then try again."
  curl -fsSL --retry 3 -o "$tmp/sums" "$FROM/SHA256SUMS.txt" || stop "It could not be downloaded. Check your internet, then try again."
  grep " [ *]$file\$" "$tmp/sums" >"$tmp/sum" || stop "The download could not be checked, so nothing was installed."
  (cd "$tmp" && sha256sum -c sum >/dev/null 2>&1) || stop "The download was damaged, so nothing was installed. Please try again."
}

# The agent runs as its own user, which can reach USB radios and its own folder and nothing else.
make_user() {
  group=
  for g in dialout uucp; do
    if getent group $g >/dev/null; then group=$g; break; fi
  done
  [ -n "$group" ] || stop "This Linux has no dialout or uucp group, which USB radios need."
  id $NAME >/dev/null 2>&1 || useradd --system --user-group --no-create-home --home-dir "$DATA" --shell /usr/sbin/nologin $NAME
  install -d -m 700 -o $NAME -g $NAME "$DATA"
}

save_key() { runuser -u $NAME -- "$PROGRAM" --data "$DATA" --key "$1" >/dev/null 2>&1; }

ask_key() {
  if [ -n "${HC_KEY:-}" ]; then
    save_key "$HC_KEY" || stop "That doesn't look like a High Charity key."
    return
  fi
  if grep -q '"key":"hc-' "$DATA/settings.json" 2>/dev/null; then
    say "Your key is kept."
    return
  fi
  (: </dev/tty) 2>/dev/null || stop "Run this in a terminal, so it can ask for your key."
  while :; do
    printf 'Paste your High Charity key, then press Enter: ' >/dev/tty
    read -r key </dev/tty || stop "No key was given."
    if save_key "$key"; then return; fi
    say "That doesn't look like a High Charity key. It starts with hc-"
  done
}

write_service() {
  cat >"$SERVICE" <<EOF
[Unit]
Description=High Charity Packet Collection Agent
After=network-online.target
Wants=network-online.target

[Service]
User=$NAME
SupplementaryGroups=$group
ExecStart=$PROGRAM --no-window --data $DATA
Restart=on-failure
RestartSec=10
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
ReadWritePaths=$DATA

[Install]
WantedBy=multi-user.target
EOF
}

# Waits for the radio to answer and High Charity to accept the key, then says how each went.
report() {
  say "Looking for your radio..."
  state=
  for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15; do
    sleep 2
    state=$(curl -fs --max-time 2 "$WINDOW/state" || true)
    case "$state" in *'"radio":true'*'"key":"ok"'* | *'"radio":true'*'"key":"refused"'*) break ;; esac
  done
  [ -n "$state" ] || stop "The agent did not start. To see why: journalctl -u $NAME"
  case "$state" in
    *'"radio":true'*) say "Radio: connected" ;;
    *) say "Radio: not found yet. Plug in a radio with Companion USB firmware; the agent keeps looking." ;;
  esac
  case "$state" in
    *'"key":"ok"'*) say "Key: accepted" ;;
    *'"key":"refused"'*) say "Key: not accepted. Ask High Charity for a new one, then remove and install again." ;;
    *) say "Key: not checked yet. The agent keeps trying." ;;
  esac
}

main() {
  [ "$(id -u)" = 0 ] || stop "Please run it with sudo."
  if [ "${1:-}" = remove ]; then
    remove
    return
  fi
  file=$(which_file) || stop "There is no agent for this kind of computer ($(uname -m))."
  for need in systemctl curl sha256sum useradd runuser; do
    command -v $need >/dev/null || stop "This Linux has no $need, which the installer needs."
  done
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  download
  make_user
  systemctl stop $NAME 2>/dev/null || true
  install -m 755 "$tmp/$file" "$PROGRAM"
  ask_key
  write_service
  systemctl daemon-reload
  systemctl enable -q $NAME
  systemctl restart $NAME
  report
  say "Version $("$PROGRAM" --version) is installed and starts with the computer."
}

main "$@"
