#!/usr/bin/env python3
"""Draw landings/public/og.png from design/tokens.css and the favicon motif.

The favicon is a dark rounded board with two scores and a centre dot. This
card uses those same shapes at social size (1200×630) and the shared token
colours. Re-run after a token change:

    python3 landings/scripts/generate-og.py
"""

from __future__ import annotations

import re
import subprocess
from pathlib import Path

from PIL import Image, ImageDraw, ImageFont

ROOT = Path(__file__).resolve().parents[2]
TOKENS = (ROOT / "design" / "tokens.css").read_text()
OUT = ROOT / "landings" / "public" / "og.png"


def token(name: str) -> str:
    match = re.search(rf"--{re.escape(name)}:\s*(#[0-9A-Fa-f]{{6}})", TOKENS)
    if not match:
        raise SystemExit(f"missing --{name} in design/tokens.css")
    return match.group(1)


def font(family: str, size: int, style: str = "Regular") -> ImageFont.FreeTypeFont:
    path = subprocess.check_output(
        ["fc-match", "-f", "%{file}", f"{family}:style={style}"],
        text=True,
    ).strip()
    return ImageFont.truetype(path, size)


def rounded(draw: ImageDraw.ImageDraw, box, radius, fill, outline=None, width=1):
    draw.rounded_rectangle(box, radius=radius, fill=fill, outline=outline, width=width)


def main() -> None:
    bg = token("gb-score-bg")
    bg_top = token("gb-score-bg-top")
    home = token("gb-score-home")
    away = token("gb-score-away")
    clock = token("gb-clock")
    accent = token("gb-accent")
    ink = token("gb-bg")
    warn = token("gb-warn")
    contrast = token("gb-accent-contrast")

    width, height = 1200, 630
    image = Image.new("RGB", (width, height), bg)
    draw = ImageDraw.Draw(image)
    for y in range(height):
        mix = y / (height - 1)
        top = tuple(int(bg_top[i : i + 2], 16) for i in (1, 3, 5))
        bottom = tuple(int(bg[i : i + 2], 16) for i in (1, 3, 5))
        colour = tuple(int(top[c] + (bottom[c] - top[c]) * mix) for c in range(3))
        draw.line([(0, y), (width, y)], fill=colour)

    word = font("Inter", 64, "Bold")
    sub = font("Inter", 32, "Regular")
    label = font("Inter", 22, "Bold")
    score = font("JetBrains Mono", 78, "Bold")
    clock_font = font("JetBrains Mono", 40, "Bold")
    small = font("Inter", 20, "Bold")

    # Wordmark, matching the site header: GameBoard · live
    x, y = 72, 150
    draw.text((x, y), "G", font=word, fill=home)
    g_width = draw.textlength("G", font=word)
    draw.text((x + g_width, y), "ame", font=word, fill=ink)
    ame = draw.textlength("ame", font=word)
    bx = x + g_width + ame
    draw.text((bx, y), "B", font=word, fill=away)
    b_width = draw.textlength("B", font=word)
    draw.text((bx + b_width, y), "oard", font=word, fill=ink)
    board = draw.textlength("GameBoard", font=word)
    dot_x = x + board + 22
    draw.ellipse((dot_x, y + 28, dot_x + 16, y + 44), fill=warn)
    draw.text((dot_x + 28, y), "live", font=word, fill=warn)

    draw.text(
        (72, 250),
        "Live scoreboards for every game",
        font=sub,
        fill=ink,
    )
    draw.text(
        (72, 310),
        "Phone  ·  Big screen  ·  Spectator link",
        font=label,
        fill=accent,
    )

    # Scoreboard card — the favicon's board, enlarged. Clock sits on its own
    # row so it does not collide with the two scores.
    card = (660, 128, 1128, 512)
    rounded(draw, card, 28, bg, outline=bg_top, width=3)
    draw.rounded_rectangle((688, 160, 780, 200), radius=20, fill=accent)
    draw.ellipse((702, 172, 716, 186), fill=contrast)
    draw.text((726, 168), "LIVE", font=small, fill=contrast)

    draw.text((720, 230), "HOME", font=label, fill=home)
    draw.text((980, 230), "AWAY", font=label, fill=away)
    draw.text((710, 262), "62", font=score, fill=home)
    draw.text((970, 262), "58", font=score, fill=away)
    clock_text = "07:42"
    clock_width = draw.textlength(clock_text, font=clock_font)
    clock_x = (card[0] + card[2] - clock_width) / 2
    draw.text((clock_x, 390), clock_text, font=clock_font, fill=clock)
    dot = (card[0] + card[2]) / 2
    draw.ellipse((dot - 8, 448, dot + 8, 464), fill=accent)

    OUT.parent.mkdir(parents=True, exist_ok=True)
    image.save(OUT, "PNG", optimize=True)
    print(f"wrote {OUT} ({OUT.stat().st_size} bytes)")


if __name__ == "__main__":
    main()
