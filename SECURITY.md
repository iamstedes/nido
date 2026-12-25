# Security

Nidō installs hooks in Claude Code, shows the commands your agents want to run and passes your
approval on. A flaw here can matter, so thank you for looking.

## Reporting a problem

Please **don't open a public issue**. Report it privately on GitHub:
[Security → Report a vulnerability](https://github.com/tinyoddthings/nido/security/advisories/new).

Say which version or commit, which system, and how to reproduce it. Leave out real tokens, transcripts
and work data: made-up ones are enough. This is a personal project, so there is no guaranteed response
time and no reward.

## Supported versions

Only the latest release and `main`. Fixes aren't brought back to earlier versions.

## What counts

For example:

- a permission approved, or an answer given, without the person's action;
- a message that reaches a session other than the one chosen;
- another user of the computer, a web page or a computer that isn't paired that can read sessions or
  answer for the person;
- the service listening on the network without having been turned on;
- a key or token shown or sent where Nidō should have hidden it. The filter only recognises known formats:
  a format it doesn't know is welcome as a normal issue, without the real key.

Programs that already run as your own user can read what you can read: Nidō doesn't protect from those.
The limits of the optional parts are written in [several computers](docs/computers.md#security) and
[Telegram](docs/telegram.md#security).

The installers aren't signed yet. Download them only from this repository's releases and compare the file
with `SHA256SUMS`.
