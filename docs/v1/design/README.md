# Design reference

The owner's mock-ups live in a design canvas:
https://claude.ai/artifact/NGdVZRCJN2VkheR6odCLSf

`mockup/` holds a copy (22 December 2026) of the canvas's foundations, component sheets and the
screens that exist in the app so far. Each `.dc.html` file is one artboard's source; the
styling is inline, so sizes, colours and spacing can be read straight from it. `canvas.json`
lists every artboard in the canvas, including the ones not copied here.

The canvas covers more than v1 (teachers, institutions, communities, an AI tutor, scholarships,
publishers, rewards). Those screens are not in scope under the current brief; see `DECISIONS.md`.

## Foundations (from `CompFoundations`)

| Token | Value | Use |
|---|---|---|
| Ink | `#15141F` | Text, primary buttons, tab bar |
| Ground | `#F4F4F1` | Page background |
| Surface | `#FFFFFF` | Rows, cards, fields |
| Muted | `#5C5B66` | Secondary text |
| Line | `#E4E3DE` | Dividers, tracks |
| Border | `#B8B7C0` | Field and chip outlines |
| Violet | `#5B3FD6` | Links, selection, progress |
| Lavender / tint | `#B9A5FF` / `#E9E3FF` | Hero cards, practice / selected state |
| Orange | `#FFBE5C` | Mock exams, scores |
| Sky | `#A9CCFF` | Past questions, passages |
| Pink | `#FFA6F6` | Library, audio |
| Mint | `#B8E8C8` | Progress, schools |
| Correct / tint | `#0A6B3B` / `#DDF3E4` | Right answers |
| Wrong / tint | `#B3261E` / `#FBE9E7` | Wrong answers |
| Notice / tint | `#6B3D00` / `#FFE9BF` | Flags, sample label |

Type: Montserrat 700 for titles and numbers, Inter for everything read. Page title 26 (30 on
desktop), section title 17, question 16–24, body 15, secondary 12–13, label 11–12 capitals.
Radius: pill for buttons and chips, 28 sheets, 24 hero cards, 18 rows and options, 16 fields.
Spacing in steps of 4; smallest tap target 44; screen padding 20 on phone, 24–32 on desktop.
Colour blocks always carry Ink text, one or two per screen. Status is never colour alone.
