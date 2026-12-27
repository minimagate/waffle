# CSS and components

Shared by Rails and Astro. Tailwind v4, configured in CSS. How it should look is in [design](../../design/SKILL.md).

## CSS before JavaScript

JavaScript is the last resort. First that fits:

1. **Native HTML:** `<dialog>`, `<details>`, `popover`, forms, links, input types.
2. **CSS:** `:has()`, `:checked`, `:focus-within`, `aria-*` and `data-*` variants, container queries, sticky and scroll snap, anchor positioning; `@starting-style` and discrete transitions for opening and closing.
3. **The server:** render the state, keep it in the URL; in Rails, Turbo.
4. **A small script:** one Stimulus controller, or one Astro `<script>` or custom element.

Taking step 4, tell the user in one line why CSS could not do it. A script flips an attribute or a class; CSS does the visual work, never inline styles beyond a custom property. One behavior per script, named for the behavior (`autosave`), never for a page; it cleans up its listeners and timers, and scripts talk through events.

## Where CSS lives

One entry file imports in order `tokens/`, `base/`, `components/`, `layout/`, `features/`, `content/`.

| Row | Use when | Where |
|---|---|---|
| 1. Utilities | One owner; the default | The markup |
| 2. Conditional utilities | A state of that owner | `aria-selected:`, `data-[current]:`, `has-checked:`, or the class merge |
| 3. Primitive class | A design-system piece used by a second feature | `components/<name>.css` in `@layer components`: `@apply` with tokens, variants as modifiers (`.btn .btn-primary`) |
| 4. Feature class | One feature, and utilities cannot express it: masks, geometry, keyframes, sibling rules | `features/<feature>.css`, prefixed (`.timeline-rail`) |
| 5. Layout, content, base | App shell; rendered markdown; element defaults | `layout/`, `content/`, `base/` |

- No class just to shorten one owner's markup.
- A feature never restyles a primitive: add a variant to it, or pass utilities.

## Tokens

| File | Holds |
|---|---|
| `tokens/palette.css` | `--color-*: initial`, then raw steps, each `light-dark(light, dark)`. Never named in markup |
| `tokens/semantic.css` | Roles made from the palette with `var()` and `color-mix()`: surfaces (`page`, `card-surface`, `field`), ink (`ink`, `ink-soft`, `ink-faint`), lines (`divider`), intents (`primary`, `success`, `warning`, `danger`) with `-hover`, `-text`, `-surface` |
| `tokens/features.css` | `--color-<feature>-<role>`, made from semantic roles when none fits |
| `tokens/scale.css` | Type sizes with their tracking, weights, leading, radii, spacing, shadows, easings, named by role (`text-meta`, `rounded-card`) |

- Color: existing role, then its intent variant, then a feature token, then a new role once several features need it. Never a hex, palette step or arbitrary value in markup.
- Nested radius is computed: `border-radius: calc(var(--radius-card) - var(--track-padding))`.

## Themes

- Tokens carry both themes, so markup needs no `dark:` for color. `light-dark()` appears only in token files.
- `base/` sets `html { color-scheme: light dark }`; `html.light` and `html.dark` force one. The user's choice (blank, `light`, `dark`) is that class, there before first paint. Other display preferences are `data-*` on `<html>`.
- The rare non-color tweak uses a `dark` variant that follows the same switch:

  ```css
  @custom-variant dark {
    &:where(.dark, .dark *) { @slot; }
    @media (prefers-color-scheme: dark) {
      &:where(:root:not(.light), :root:not(.light) *) { @slot; }
    }
  }
  ```

## Components

The look lives in the primitive class, so both frameworks share it. First that fits:

1. **Inline markup** with utilities or a primitive class. A button is `.btn`, not a component.
2. **A partial or area component** when one resource or area repeats it.
3. **A shared component** (ViewComponent, or Astro `ui/`) only for reused structure with slots, checked options or logic.

- Variants are a fixed map from name to classes; an unknown name fails.
- Data comes in as arguments, caller markup as slots, extra styling through one class argument per part. No style flags.
- A shared component knows only its mechanics: a dialog opens and closes, the caller brings title, content and actions.
- Mode flags or branching on the caller mean it should be split. No hash of options passed through several layers.
- Icons are files from one set, rendered one way, never hand-drawn.

Check: build the assets, then the browser in both themes. No tests of markup or classes.
