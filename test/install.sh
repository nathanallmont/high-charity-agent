#!/bin/bash
# Installs, updates and removes the agent on a throwaway Linux machine, with a pretend USB radio plugged in.
set -euo pipefail
cd "$(dirname "$0")/.."
key="hc-$(printf '0%.0s' {1..40})"
state() { curl -fs http://127.0.0.1:8462/state; }
want() { grep -qF -- "$1" <<<"$2" || { echo "wanted: $1"; echo "got: $2"; sudo journalctl -u high-charity-agent --no-pager | tail -20; exit 1; }; }
pipe() { cat install.sh | sudo env HC_KEY="${KEY:-}" sh -s -- "$@"; }

# Nothing from this test may reach High Charity.
for host in high-charity.online "$(grep -oE '[a-z]+\.supabase\.co' address.go)"; do echo "127.0.0.1 $host" | sudo tee -a /etc/hosts; done

echo "== refuses without sudo, without a terminal and with a bad key"
want "with sudo" "$(sh install.sh 2>&1 || true)"
want "ask for your key" "$(sudo setsid sh install.sh </dev/null 2>&1 || true)"
want "doesn't look like" "$(KEY=nonsense pipe 2>&1 || true)"

echo "== asks for the key and installs, no radio"
out=$(printf 'wrong\n%s\n' "$key" | script -qec "cat install.sh | sudo sh" /dev/null)
echo "$out"
want "It starts with hc-" "$out"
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

echo "== removes everything"
pipe remove
if id high-charity-agent 2>/dev/null; then exit 1; fi
for left in /usr/local/bin/high-charity-agent /etc/systemd/system/high-charity-agent.service /var/lib/high-charity-agent; do
  if sudo test -e "$left"; then echo "left behind: $left"; exit 1; fi
done
pipe remove
echo "All passed"
