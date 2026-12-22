# Several computers in Nidō

You can see in one Nidō only the sessions of several of your computers: approve or deny permissions, read
the answers and write. It is off until you turn it on, and needs the new `agentctl`
([BACKEND-NOSTRO.md](BACKEND-NOSTRO.md)) on both.

## Joining them

Nidō must be running on both, on the same network (or the same VPN).

1. On the computer **to be seen**: `agentctl computers share`. Read, answer `y` and copy the code.
2. On the computer **you watch from**: `agentctl computers add`, and paste the code.

The code works once, for ten minutes. To see each other, repeat in the other direction.

| Command | What it does |
| --- | --- |
| `agentctl computers` | lists the joined computers and says whether they answer |
| `agentctl computers share [address]` | lets this computer be seen; by default it listens on `:7353`, or for example `192.0.2.10:7353` |
| `agentctl computers invite` | a code for one more computer |
| `agentctl computers revoke <name>` | takes a computer's access away, within a few seconds |
| `agentctl computers stop` | closes the door: nobody sees this computer any more |
| `agentctl computers remove <name>` | stops showing another computer here |

## What changes in the app

- Remote sessions are in the same list, with the computer's name next to the folder:
  "checkout-api · laptop". They show up in [Telegram](telegram.md) notices too.
- Permissions, questions, texts and reading the answer go to the right computer. If it doesn't answer, Nidō
  says so and doesn't retry on its own: the message may have arrived.
- A remote session's window can't be brought to the front, nor can a new one be opened over there.
- If the connection drops, permission requests disappear at once and the sessions after ten seconds.
  Nidō retries by itself. The remote session goes on and asks for permission on its own computer.

## Security

- Without `share` no port is opened.
- The connection uses TLS 1.3 both ways. Each computer recognises the other by the fingerprint of its
  certificate, which travels in the code: there are no servers in between and no external authorities.
- Whoever isn't paired can't even connect. While a code is valid they can only try to pair,
  and the code holds 128 random bits.
- A paired computer **sees the sessions, approves permissions and writes to the sessions**: pair only
  computers of yours. It can't change hooks or settings, start sessions, or see the computers joined to this one.
- The key and pairings are in `computers/`, in Nidō's data folder, readable only by you.
- Don't open the port on your router. Away from home use a VPN.

Some day a watch or a phone could pair the same way, with a key of its own.

## What was tested

On 22 December 2026, on Linux: automated tests with real services and real TLS on the same machine
(permissions, text passed to the other service, drop and return, revocation, expired or used codes, strangers
rejected) and two separate `agentctl` joined with the commands. With the real app on Xvfb, a permission asked
to the second service (by a fake hook) appeared in the pill and "Approve" reached the hook.

**Not tested:** two real computers, a real network, the firewall, Windows and macOS (compiled only), real Claude Code.
