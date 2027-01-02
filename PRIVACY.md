# Privacy: High Charity Packet Collection Agent

The agent sends what your MeshCore radio hears to [High Charity](https://high-charity.online), a public map of the mesh. It sends nothing your radio hears until you join with the code High Charity sends you.

## What is sent

| Sent | Why |
| --- | --- |
| Your key, which the agent makes when you join | So High Charity knows the packets come from someone it trusts |
| When each packet was heard, how strongly, its type and the repeaters it passed | To draw the connections between repeaters |
| From adverts, which nodes broadcast about themselves for anyone to hear: name, type, public key and position | To show repeaters on the map |
| The agent's version | To help with problems |

Once a day it also asks high-charity.online where to send. Versions not from the Microsoft Store then ask GitHub whether a newer one is out.

## What is never sent

Message contents, your radio's private key, your contacts, your location, or anything else on your computer.

## What is kept, and who sees it

- Packets are not stored. High Charity keeps the connections, the nodes heard and how many packets you sent.
- Connections, nodes and the name given to your key are shown publicly on the map.
- Connections and nodes not heard again are deleted after 30 days, the next time your agent sends.
- High Charity keeps only a one-way fingerprint of your key.
- The website and database run on Vercel and Supabase. As with any website, they see your internet address.
- Nothing is sold, used for advertising or shared with anyone else.

## On your computer

Your key, your settings and up to 20,000 packets waiting to be sent are kept in the agent's own folder. Uninstalling the Microsoft Store version deletes them; for the other downloads, see [Stop taking part](README.md#stop-taking-part).

## Stopping

**Pause** or **Quit** stops it at once. To have everything only your radio heard taken off the map and your key deleted, email [privacy@setcourse.site](mailto:privacy@setcourse.site). Never put your key in the email.

## Contact

For anything about privacy, email [privacy@setcourse.site](mailto:privacy@setcourse.site).
