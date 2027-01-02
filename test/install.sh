#!/bin/bash
# Installs, updates and removes the agent on a throwaway Linux machine, with a pretend USB radio plugged in.
set -euo pipefail
cd "$(dirname "$0")/.."
key="hc-$(printf '0%.0s' {1..40})"
state() { curl -fs http://127.0.0.1:8462/state; }
want() { grep -qF -- "$1" <<<"$2" || { echo "wanted: $1"; echo "got: $2"; sudo journalctl -u high-charity-agent --no-pager | tail -20; exit 1; }; }
pipe() { cat /tmp/agent/install.sh | sudo env HC_KEY="${KEY:-}" sh -s -- "$@"; }

# The installer is pointed at this version's own agent, not the last release.
mkdir -p /tmp/agent
build() { CGO_ENABLED=0 GOOS=linux GOARCH=$2 GOARM=6 go build -ldflags "-X main.version=9.9.9" -o "/tmp/agent/$1" .; }
build high-charity-agent-linux amd64
build high-charity-agent-pi-64bit arm64
build high-charity-agent-pi-32bit arm
(cd /tmp/agent && sha256sum high-charity-agent-* >SHA256SUMS.txt)
sed 's#^FROM=.*#FROM=http://127.0.0.1:9463#' install.sh >/tmp/agent/install.sh
grep -qx 'FROM=http://127.0.0.1:9463' /tmp/agent/install.sh
python3 -m http.server 9463 --bind 127.0.0.1 --directory /tmp/agent >/dev/null 2>&1 &

# Nothing from this test may reach High Charity.
for host in high-charity.online "$(grep -oE '[a-z]+\.supabase\.co' address.go)"; do echo "127.0.0.1 $host" | sudo tee -a /etc/hosts; done

echo "== refuses without sudo, without a terminal and with a bad key"
want "with sudo" "$(sh /tmp/agent/install.sh 2>&1 || true)"
want "ask for your code" "$(sudo setsid sh /tmp/agent/install.sh </dev/null 2>&1 || true)"
want "doesn't look like" "$(KEY=nonsense pipe 2>&1 || true)"

echo "== asks for the code and installs, no radio"
out=$(printf 'wrong\n%s\n' "$key" | script -qec "cat /tmp/agent/install.sh | sudo sh" /dev/null)
echo "$out"
want "like K7Q4-MP2X" "$out"
want "Radio: not found yet" "$out"
want "starts with the computer" "$out"
want "enabled" "$(systemctl is-enabled high-charity-agent)"
want "high-charity-agent" "$(ps -o user:30= -C high-charity-agent)"
want "600 high-charity-agent" "$(sudo stat -c '%a %U' /var/lib/high-charity-agent/settings.json)"

echo "== finds a USB radio by itself"
sudo modprobe usbip-vudc
sudo modprobe g_serial
sudo modprobe cdc_acm
sudo modprobe vhci-hcd
sudo usbipd -D --device
sleep 1
sudo usbip attach -r 127.0.0.1 -d usbip-vudc.0
sleep 2
ls -l /dev/ttyACM0 /dev/ttyGS0
sudo python3 test/radio.py /dev/ttyGS0 &
for _ in $(seq 20); do sleep 1; [[ $(state) == *'"radio":true'*'"heard":'[1-9]* ]] && break; done
state
want '"radio":true' "$(state)"
[[ $(state) == *'"heard":'[1-9]* ]]

echo "== updates and keeps the key"
out=$(pipe)
echo "$out"
want "Your key is kept" "$out"
want "Radio: connected" "$out"

echo "== comes back after a crash"
sudo systemctl kill -s KILL high-charity-agent
sleep 13
want active "$(systemctl is-active high-charity-agent || true)"

echo "== a program that can't run here, or a failed update, leaves the old one running"
mkdir -p /tmp/other /tmp/full
other=x86_64
if [ "$(uname -m)" = x86_64 ]; then other=aarch64; fi
printf '#!/bin/sh\necho %s\n' $other >/tmp/other/uname
printf '#!/bin/sh\necho "No space left on device" >&2\nexit 1\n' >/tmp/full/mv
chmod +x /tmp/other/uname /tmp/full/mv
for broken in other full; do
  out=$(cat /tmp/agent/install.sh | sudo env PATH="/tmp/$broken:$PATH" sh 2>&1) && { echo "should have failed: $out"; exit 1; }
  echo "$out"
  case $broken in other) want "can't run on this computer" "$out" ;; full) want "No space left" "$out" ;; esac
  sleep 2
  want '"radio"' "$(state)"
  want active "$(systemctl is-active high-charity-agent || true)"
done
if ls /usr/local/bin/*.new /etc/systemd/system/*.new 2>/dev/null; then exit 1; fi

if [ "$(uname -m)" = aarch64 ]; then
  echo "== the 32-bit Pi version works"
  mkdir -p /tmp/pi32
  printf '#!/bin/sh\necho armv7l\n' >/tmp/pi32/uname
  chmod +x /tmp/pi32/uname
  want "Radio: connected" "$(sudo env PATH="/tmp/pi32:$PATH" sh /tmp/agent/install.sh)"
  want "32-bit" "$(file /usr/local/bin/high-charity-agent)"
fi

echo "== a refused key can be replaced"
new="hc-$(printf '1%.0s' {1..40})"
python3 test/server.py "$new" K7Q4MP2X &
sudo mkdir -p /etc/systemd/system/high-charity-agent.service.d
printf '[Service]\nExecStart=\nExecStart=/usr/local/bin/high-charity-agent --no-window --data /var/lib/high-charity-agent --url http://127.0.0.1:9462\n' |
  sudo tee /etc/systemd/system/high-charity-agent.service.d/test.conf
want "not accepted" "$(pipe)"
out=$(printf '%s\n' "$new" | script -qec "cat /tmp/agent/install.sh | sudo sh" /dev/null)
echo "$out"
want "Key: not accepted" "$out"
want "Key: accepted" "$out"
want "Radio: connected" "$out"
sudo grep -q "$new" /var/lib/high-charity-agent/settings.json

echo "== a code is swapped for a key, and a wrong one keeps the key in use"
want "Code: not accepted" "$(KEY=2222-2222 pipe)"
sudo grep -q "$new" /var/lib/high-charity-agent/settings.json
out=$(printf 'k7q4-mp2x\n' | script -qec "cat /tmp/agent/install.sh | sudo env HC_KEY=33333333 sh; cat /tmp/agent/install.sh | sudo env HC_KEY=k7q4-mp2x sh" /dev/null)
echo "$out"
want "Code: not accepted" "$out"
want "Key: accepted" "$out"
sudo grep -qE '"key":"hc-[0-9a-f]{40}"' /var/lib/high-charity-agent/settings.json
if sudo grep -qE "$new|K7Q4MP2X" /var/lib/high-charity-agent/settings.json; then echo "the code was not swapped"; exit 1; fi

echo "== removes everything"
pipe remove
if id high-charity-agent 2>/dev/null; then exit 1; fi
for left in /usr/local/bin/high-charity-agent /etc/systemd/system/high-charity-agent.service /var/lib/high-charity-agent; do
  if sudo test -e "$left"; then echo "left behind: $left"; exit 1; fi
done
pipe remove
sudo rm -r /etc/systemd/system/high-charity-agent.service.d

echo "== takes over from an agent set up by hand"
by_hand() {
  mkdir -p ~/.config/high-charity-agent
  echo "{\"key\":\"$key\",\"paused\":false}" >~/.config/high-charity-agent/settings.json
  echo '{"waiting":[{"at":1,"route":"flood","type":2,"hops":0}]}' >~/.config/high-charity-agent/waiting.json
}
by_hand
curl -fsSL -o /tmp/by-hand "https://github.com/nathanallmont/high-charity-agent/releases/latest/download/$([ "$(uname -m)" = x86_64 ] && echo high-charity-agent-linux || echo high-charity-agent-pi-64bit)"
chmod +x /tmp/by-hand
/tmp/by-hand --no-window --port /dev/null &
hand=$!
sleep 2
out=$(pipe 2>&1) && { echo "should have refused: $out"; exit 1; }
want "already using" "$out"
kill $hand
sleep 2
out=$(pipe)
echo "$out"
want "Your key is kept" "$out"
[[ $(state) == *'"waiting":'[1-9]* ]]
if [ -e ~/.config/high-charity-agent ]; then echo "old folder left"; exit 1; fi
by_hand
pipe remove
if [ -e ~/.config/high-charity-agent ]; then echo "old folder left after remove"; exit 1; fi

echo "== another program that takes the agent's address is never sent the key"
sudo mkdir -p /etc/systemd/system/high-charity-agent.service.d
printf '[Service]\nExecStartPre=/bin/sleep 2\n' | sudo tee /etc/systemd/system/high-charity-agent.service.d/test.conf
python3 test/impostor.py >/tmp/impostor &
KEY=$key pipe || true
cat /tmp/impostor
want "/state" "$(cat /tmp/impostor)"
if grep -q "hc-" /tmp/impostor; then echo "the key was sent to it"; exit 1; fi
want active "$(systemctl is-active high-charity-agent || true)"
sudo grep -q "$key" /var/lib/high-charity-agent/settings.json
pipe remove
echo "All passed"
