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

# Finds the key and unsent packets of an agent set up by hand, before this installer did it.
find_old() {
  for user in "$(systemctl show -p User --value $NAME 2>/dev/null)" "${SUDO_USER:-}"; do
    [ -n "$user" ] || continue
    old=$(getent passwd "$user" | cut -d: -f6)/.config/$NAME
    if [ -f "$old/settings.json" ]; then return 0; fi
  done
  old=
  return 1
}

remove() {
  while find_old; do rm -rf "$old"; done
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

move_old() {
  if [ -z "$old" ] || has_key "$DATA"; then return 0; fi
  for f in waiting.json settings.json; do
    if [ -f "$old/$f" ]; then install -m 600 -o $NAME -g $NAME "$old/$f" "$DATA/$f"; fi
  done
  rm -rf "$old"
}

has_key() { grep -q '"key":"hc-' "$1/settings.json" 2>/dev/null; }
has_terminal() { (: </dev/tty) 2>/dev/null; }

good_key() {
  key=$(printf %s "$1" | tr -d '[:space:]' | tr '[:upper:]' '[:lower:]')
  printf '%s\n' "$key" | grep -qxE 'hc-[0-9a-f]{40}'
}

ask_key() {
  if [ -n "${HC_KEY:-}" ]; then
    good_key "$HC_KEY" || stop "That doesn't look like a High Charity key."
    return
  fi
  has_terminal || stop "Run this in a terminal, so it can ask for your key."
  while :; do
    printf 'Paste your High Charity key, then press Enter: ' >/dev/tty
    read -r typed </dev/tty || stop "No key was given."
    if good_key "$typed"; then return; fi
    say "That doesn't look like a High Charity key. It starts with hc-"
  done
}

# Written while the agent is stopped, straight into its own folder, so no other program or user can see it.
save_key() {
  paused=false
  if grep -q '"paused":true' "$DATA/settings.json" 2>/dev/null; then paused=true; fi
  # shellcheck disable=SC2016
  printf '{"key":"%s","paused":%s}' "$key" $paused |
    runuser -u $NAME -- sh -c 'umask 077; cat >"$1.new" && mv "$1.new" "$1"' sh "$DATA/settings.json" ||
    stop "Your key could not be saved."
}

write_service() {
  cat >"$SERVICE.new" <<EOF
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

running() { systemctl -q is-active $NAME && state=$(curl -fs --noproxy '*' --max-time 5 "$WINDOW/state"); }

wait_running() {
  for _ in 1 2 3 4 5 6 7 8 9 10; do
    sleep 1
    if running; then return; fi
  done
  stop "The agent did not start. To see why: journalctl -u $NAME"
}

# Waits for the radio to answer and High Charity to check the key.
wait_checked() {
  for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15; do
    sleep 2
    running || stop "The agent stopped. To see why: journalctl -u $NAME"
    case "$state" in *'"radio":true'*'"key":"ok"'* | *'"key":"refused"'*) return ;; esac
  done
}

report() {
  say "Looking for your radio..."
  wait_checked
  while :; do
    case "$state" in *'"key":"refused"'*) ;; *) break ;; esac
    say "Key: not accepted. Ask High Charity for a new one."
    if [ -n "${HC_KEY:-}" ] || ! has_terminal; then break; fi
    say "The agent keeps running: press Ctrl+C to stop here, and run this again when you have the new key."
    ask_key
    stopped=yes
    systemctl stop $NAME
    save_key
    systemctl start $NAME
    stopped=
    wait_running
    wait_checked
  done
  case "$state" in
    *'"radio":true'*) say "Radio: connected" ;;
    *) say "Radio: not found yet. Plug in a radio with Companion USB firmware; the agent keeps looking." ;;
  esac
  case "$state" in
    *'"key":"ok"'*) say "Key: accepted" ;;
    *'"key":"refused"'*) ;;
    *) say "Key: not checked yet. The agent keeps trying." ;;
  esac
}

# However it ends, nothing half-done is left and an agent that was running still is.
tidy() {
  rm -rf "$tmp" "$PROGRAM.new" "$SERVICE.new"
  if [ -n "$stopped" ]; then systemctl start $NAME || true; fi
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
  if ! find_old && ! has_key "$DATA" && [ -z "${HC_KEY:-}" ] && ! has_terminal; then
    stop "Run this in a terminal, so it can ask for your key."
  fi
  stopped=
  tmp=$(mktemp -d)
  trap tidy EXIT
  download
  install -m 755 "$tmp/$file" "$PROGRAM.new"
  version=$("$PROGRAM.new" --version 2>&1) || stop "The agent can't run on this computer: $version"
  key=
  if [ -n "${HC_KEY:-}" ] || ! { has_key "$DATA" || has_key "$old"; }; then ask_key; fi
  make_user
  write_service

  if systemctl -q is-active $NAME; then stopped=yes; fi
  systemctl stop $NAME 2>/dev/null || true
  busy=0
  curl -s --noproxy '*' --max-time 5 -o /dev/null "$WINDOW" || busy=$?
  [ $busy = 7 ] || stop "Something is already using $WINDOW. If the agent is open, quit it, then run this again."
  move_old
  if [ -n "$key" ]; then save_key; else say "Your key is kept."; fi
  mv "$PROGRAM.new" "$PROGRAM"
  mv "$SERVICE.new" "$SERVICE"
  systemctl daemon-reload
  systemctl enable -q $NAME
  systemctl restart $NAME
  stopped=

  wait_running
  report
  say "Version $version is installed and starts with the computer."
}

main "$@"
