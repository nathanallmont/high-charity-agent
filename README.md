# High Charity Packet Collection Agent

A small program that sends what your MeshCore radio hears to the [High Charity](https://high-charity.online) map.

You need a key first: see [Join us](https://high-charity.online/join).

## What you need

- A spare MeshCore radio with the **Companion USB** firmware
- A USB cable that carries data
- A Windows PC, Linux PC or Raspberry Pi that stays on and awake

## Windows

1. Download [High-Charity-Agent-Windows.exe](https://github.com/nathanallmont/high-charity-agent/releases/latest/download/High-Charity-Agent-Windows.exe).
2. Open it. Windows may say it doesn't recognise the program, because it isn't signed: choose **More info**, then **Run anyway**.
3. Plug in your radio, paste in your key and choose **Save**.

**Minimise** puts the window away and leaves the agent running, as the icon by the clock: click it to see the window again, or right-click it to pause or quit. To start it with Windows, press Windows+R, type `shell:startup`, and put a shortcut to the program in that folder.

## Raspberry Pi and Linux

Use `high-charity-agent-pi-64bit`, `high-charity-agent-pi-32bit` (older Pis) or `high-charity-agent-linux` (PCs) in the first line.

```sh
curl -fL -o high-charity-agent https://github.com/nathanallmont/high-charity-agent/releases/latest/download/high-charity-agent-pi-64bit
chmod +x high-charity-agent
./high-charity-agent --key YOUR-KEY
sudo usermod -aG dialout "$USER"
```

Then have it start with the computer:

```sh
sudo tee /etc/systemd/system/high-charity-agent.service >/dev/null <<EOF
[Unit]
Description=High Charity Packet Collection Agent
After=network-online.target
Wants=network-online.target

[Service]
User=$USER
SupplementaryGroups=dialout
ExecStart="$PWD/high-charity-agent" --no-window
Restart=always
RestartSec=10
NoNewPrivileges=true

[Install]
WantedBy=multi-user.target
EOF
sudo systemctl enable --now high-charity-agent
```

`journalctl -u high-charity-agent` shows what it is doing. On a desktop, http://127.0.0.1:8462 shows its window.

## Updating

The window says when an update is available; on a Pi or server, the log does. Quit the agent, then replace it with the new download: your key is kept. Nothing is ever installed by itself.

## What is sent

| Sent | Never sent |
| --- | --- |
| When a packet was heard, how strongly, its type and the repeaters it passed | Message contents |
| From adverts, which nodes broadcast themselves: name, type, key and position | Your radio's private key, contacts or location |

The tower in the window flashes amber (RX) when your radio hears a packet and teal (TX) when packets go to High Charity over the internet. The agent never transmits on your radio. It sends every 5 minutes over an encrypted connection, and keeps up to 20,000 packets while your internet is down. Once a day it asks high-charity.online where to send, so High Charity can move without you doing anything.

If your radio broadcasts its own position in adverts, other people's radios can already hear it; that is a setting on your radio.

See also the [privacy page](PRIVACY.md).

## Options

| Option | What it does |
| --- | --- |
| `--port COM3` | Use this port instead of finding the radio |
| `--key KEY` | Save your key, then stop |
| `--no-window` | Run without opening the window |

## Stop taking part

Quit the agent and delete it. Your key and anything unsent are in `high-charity-agent` inside `%AppData%` (Windows) or `~/.config` (Linux).

MIT licence. The lettering is Bebas Neue and Manrope, under the SIL Open Font License (see `fonts`).
