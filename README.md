# High Charity Packet Collection Agent

A small program that sends what your MeshCore radio hears to the [High Charity](https://high-charity.online) map.

You need a code first: see [Join us](https://high-charity.online/join).

## What you need

- A spare MeshCore radio with the **Companion USB** firmware
- A USB cable that carries data
- A Windows PC, Linux PC or Raspberry Pi that stays on and awake

## Windows

1. Download [High-Charity-Agent-Windows.exe](https://github.com/nathanallmont/high-charity-agent/releases/latest/download/High-Charity-Agent-Windows.exe).
2. Open it. Windows may say it doesn't recognise the program, because it isn't signed: choose **More info**, then **Run anyway**.
3. Plug in your radio, type in the code we sent you and choose **Join**. If you have a long key instead, choose **I have a key**.

**Minimise** puts the window away and leaves the agent running, as the icon by the clock: click it to see the window again, or right-click it to pause or quit. To start it with Windows, press Windows+R, type `shell:startup`, and put a shortcut to the program in that folder.

## Raspberry Pi and Linux (in testing)

Plug in your radio, then paste this into a terminal:

```sh
curl -fsSL https://raw.githubusercontent.com/nathanallmont/high-charity-agent/main/install.sh | sudo sh
```

It picks the right version for your computer, checks the download, asks for your code and starts the agent with the computer. The agent runs as its own user, which can reach USB radios and its own folder (`/var/lib/high-charity-agent`). [Read what it does](install.sh) first if you like.

`journalctl -u high-charity-agent` shows what the agent is doing. On a desktop, http://127.0.0.1:8462 shows its window.

It has been tested on 64-bit Linux with a pretend USB radio, not yet on a real Raspberry Pi. Please say how you get on.

## Updating

The window says when an update is available; on a Pi or server, the log does. On Windows, quit the agent, then replace it with the new download. On a Pi or Linux PC, run the same line again; if you first set the agent up by hand, it moves your key and unsent packets across. Your key is kept, or a code is asked for if High Charity no longer accepts it. Nothing is ever installed by itself.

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
| `--key CODE` | Save your code or key, then stop |
| `--no-window` | Run without opening the window |

## Stop taking part

On Windows, quit the agent and delete it; your key and anything unsent are in `high-charity-agent` inside `%AppData%`. On a Pi or Linux PC, this removes everything:

```sh
curl -fsSL https://raw.githubusercontent.com/nathanallmont/high-charity-agent/main/install.sh | sudo sh -s -- remove
```

MIT licence. The lettering is Bebas Neue and Manrope, under the SIL Open Font License (see `fonts`).
