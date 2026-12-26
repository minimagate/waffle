# Delight

A real part of waffle, not decoration. Built in, not configured. It must feel good and never cost the work anything.

## Style

- Minimal pixel game: sprites in half blocks (`▀▄`) and truecolor, two square pixels per cell. Small, few colours, crisp.
- Warm palette from the tiers: butter cream, caramel gold, maple brown, plus the terminal's neutrals. Colour still means something: the sprite, the active tier, diffs, errors.
- Printed scrollback stays calm and never moves.

## Where it lives

Only in the header and the live area.

| Place | What |
|---|---|
| Header | The waffle sprite in its variant for the moment, and the greeting line; animated while the session is empty |
| Working indicator | The animated sprite and the rotating word |
| Around the prompt | Weather and seasonal particles in the empty lines of the live area |
| Turn end | A short moment on the sprite: syrup after a long turn that went well, a slightly burnt waffle after an error |

## Context

What picks the sprite, words, greeting and particles:

- **Time of day:** morning, afternoon, evening, late night (a quieter greeting, a moon).
- **Season:** snow in winter, blossom in spring, sun in summer, falling leaves in autumn.
- **Dates:** Christmas (snow and a hat on the waffle), New Year (fireworks at midnight), Halloween, and other days I add in code.
- **Work:** a long session, the first session of the day, a project I return to, tests just passed, a turn that ran long.
- **Weekday:** Friday afternoons, Monday mornings.

Greetings and words are short, warm and never repeat twice in a row.

## Rules

- Animation runs on its own ticker in the TUI, never on the core's goroutines; at most about 15 frames a second.
- No animation when output is not a terminal, or headless.
- Every sprite and line has a plain fallback for terminals without truecolor.
