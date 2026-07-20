# Gameboard backend ownership

`backend/gameboard` owns Gameboard domain, storage, HTTP application behavior,
invite composition and non-bot integration. `integration` uses only contracts
and narrow host ports. It must not import Sneat-Go, bot frameworks, or sibling
implementation backends. Telegram delivery belongs in
`sneat-bots/extensions/gameboard`.
