# Astro

Static by default, zero JavaScript by default, strict TypeScript, Tailwind through Vite. Markup, styles and scripts also follow [css](css.md).

| What | Where |
|---|---|
| Pages: load, compose, render | `src/pages/`, nouns in URLs |
| Logic worth reusing or testing | `src/lib/<area>.ts`, plain functions. No `utils/` or `services/` |
| Content and structured lists | Collections with a schema. One shared getter filters drafts |
| Writes | An Action per use case, calling one `src/lib` function; the form works without JavaScript |
| Endpoints | Only for feeds, files and outside callers |
| A piece one area repeats | `src/components/<area>/` |
| A shared component | `src/components/ui/`, `interface Props`, variants as an `as const` map, one `class` prop merged with `class:list` |
| Page frames | `src/layouts/` |
| Styles | `src/styles/`, entry `global.css`, imported once in the base layout |

- A framework island only when interaction needs state the page cannot hold, and only in a framework the project already uses.
- A scoped `<style>` counts as a feature class: it starts with `@reference` to `global.css` and uses tokens.
- Theme on a static site: an `is:inline` script in `<head>` reads `localStorage.theme` and sets the class on `<html>` before paint; reapply it on `astro:after-swap` with view transitions.
- Store facts in content; derive reading time, excerpts and order in `src/lib`.

Check: `astro check`, `astro build`, Vitest for `src/lib`, then the browser.
