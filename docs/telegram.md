# Nidō on Telegram

With Telegram you get the sessions' notices on your phone and answer from there. It is off until you
connect it. It works while Nidō is running on the computer, and only with the new `agentctl`
([BACKEND-NOSTRO.md](BACKEND-NOSTRO.md)). The bot writes in the computer's language: the examples below
are in English, and the Italian commands (`/sessioni`, `/pausa`, `/riprendi`) work too.

## Connecting it

On the computer:

```sh
agentctl telegram setup    # asks for the bot's token and shows a code
agentctl telegram status
agentctl telegram off      # disconnects and deletes the token from this computer
```

`setup` explains the steps: you create a bot of your own with @BotFather, paste the token, open the link with
the code and confirm on the computer that it is you. The code is valid for five minutes and works once.

## What it does

| When | What arrives | What you can do |
| --- | --- | --- |
| A session asks for permission | folder, tool, command | **Approve** or **Deny** |
| A session asks a question | question and options | pick a number or answer in words, if the session allows it |
| A session has finished, has an error or is waiting | a notice | read the last answer, write to the session |

- To write to a session, **reply to one of its messages**. `/sessions` lists them. A text that isn't a
  reply to anything is not sent.
- "Delivered" appears only if the service confirms it. You can write only to the sessions the app can
  write to as well; for the others, Nidō says why.
- `/pause` stops the notices, permissions included; `/resume` turns them back on.
- A permission waits 45 seconds, then you answer on the computer. For more time, in `config.json`:
  `{"desk": {"permissionWaitSeconds": 80}}`. Past 90 seconds Claude Code stops waiting anyway.

## Security

- Nidō calls Telegram; nobody can call Nidō. No port is opened.
- Only **one person, in one private chat** is listened to. Everything else is ignored.
- A permission is approved only with the button of that request. If the command is too long to see
  in full, it can only be denied.
- A message that arrives more than two minutes late is not sent to the session. After a
  restart the old buttons do nothing.
- If Nidō stops while handling a message, the message may be lost but doesn't arrive twice.
- Folder, title, commands and questions **go through Telegram's servers**, and chats with bots are not
  end-to-end encrypted. The text of answers is sent only if you ask for it. Recognised keys and tokens
  are hidden, but the filter can't recognise all of them.
- Whoever holds your Telegram can approve permissions. Use the phone's lock and Telegram's two-step
  verification.
- The token is in `nido-telegram.json`, in Nidō's data folder, readable only by you. If you lose it,
  cancel it with `/revoke` to @BotFather.

## What was tested

On 22 December 2026, on Linux: automated tests with a fake Telegram and the real service (approve,
deny, read the answer) and with a fake service (text to the right session exactly once, questions,
strangers ignored, pause, disconnect). Fields and limits were checked against the official
documentation.

**Not tested:** a real bot, a real phone, real Claude Code, Windows and macOS (compiled only).
