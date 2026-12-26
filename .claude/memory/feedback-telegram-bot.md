---
name: feedback-telegram-bot
description: one bot, one live pinned message edited in place; no routine messages in the chat (user directive)
type: feedback
---

The Telegram bot (NixOS repo, `legkyi-monitor.nix`, `telegram-notify.nix`) keeps one pinned card and edits it. Routine news goes
to the card with `telegram-notify -s`; only trouble makes a message, keyed with `-k` and removed with `-d` on recovery.

**Why:** the owner asked for "just persistently shows updated info, not spam it into chat" and does not want the bot split in two.
**How to apply:** a new notification is `-s` (card) unless someone must act now; new functions are buttons on the card, not commands.
