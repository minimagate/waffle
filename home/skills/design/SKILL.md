---
name: design
description: Visual design rules in any stack - spacing, corner radius, typography, colour, motion, states, and avoiding the generic AI look. Use for any UI work.
---

# Design

Quiet, compact and precise. The project's own tokens and screens win; the numbers here are the defaults when it has none. How to build it is in [stack](../stack/SKILL.md).

## Space

- 4px grid. Inside a group 4-8px, between groups 12-16px, between page sections 40px. Space inside a group is always smaller than the space around it.
- Compact controls: 28px high, 24px small, 12px side padding, 8px between icon and text. Extend the touch area on touch screens, not the look.
- Align to shared edges. No dead zones, no oversized padding, no empty cards.

## Corner radius

- **Inner radius = outer radius - padding.** A 10px track with 2px padding holds 8px tabs. At zero or less, use a small radius (4px) or none.
- A small scale by role: 4px wells, 7px controls, 10px cards, 12px large composers. Full round only for avatars, dots, switches and pills. Never one big radius everywhere.

## Type

- One sans family. Few sizes, by role: 28 page title, 22 heading, 15 label, 14 body, 13 controls and meta, 12 caption.
- Hierarchy from ink shade first, then weight, then size. Weights stay light: 400 text, 450-500 emphasis, no heavy bold.
- Large text gets tighter tracking (-0.02em at 22px, -0.03em at 28px). Prose line height 1.65, about 65 characters wide.
- Monospace only for code, formulas and keys to type. Numbers that align or change use tabular figures, not monospace.
- Sentence case everywhere.

## Colour and depth

- Neutral surfaces and three or four ink shades. Colour only carries meaning: the primary action, a status, a data series. Pair it with a label.
- One separator at a time: space, then a surface shift, then a hairline. Shadows only on things that float: menus, dialogs, popovers.
- Every theme is designed, with readable contrast in each.

## Motion

- Motion explains a change: open, close, move, save. 150-250ms, ease-out, respecting reduced motion.
- Hover changes colour or surface slightly, and only on things that can be clicked.

## Never: the generic AI look

- Gradients, glows, glass, blobs, purple-blue accents, gradient text.
- Cards inside cards, border plus shadow, coloured left stripes, everything in a card, rows of three equal feature boxes.
- Hover lift, scale or glow on cards; fade-in on scroll; pulsing dots.
- Invented metrics, badges or status dots; uppercase eyebrow labels; subtitles that repeat the title; marketing copy in app screens.
- Emoji, sparkles, icons in tinted squares, an icon beside every label. Icons come from the project's one set, only where they help find an action.
- Everything centred, several primary buttons on a screen, placeholder names or text.

## Finish

Design the empty, loading, error, disabled, selected and long-text states. Keyboard, focus and labels work. Then look at it in a real browser, wide and narrow, in every theme, and compare it with a neighbouring screen. Say so when you could not.
