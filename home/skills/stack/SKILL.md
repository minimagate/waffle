---
name: stack
description: How we structure code in each technology - CSS, tokens, themes, components and CSS over JavaScript; Rails routes, controllers and models; Astro. Use before touching any of them.
---

# Stack

Our own choices only; for everything else follow the framework's conventions. Before the first edit, read the page of every technology you touch:

| Touching | Read |
|---|---|
| Styles, tokens, themes, markup, UI components, Stimulus or page scripts, in any framework | [css](references/css.md) |
| Rails: routes, controllers, models, policies, migrations, views, tests | [rails](references/rails.md) |
| Astro: pages, content, actions, components | [astro](references/astro.md) |

An `.erb` or `.astro` file with markup needs two pages: css and its framework's.

- **Ladders:** each table is ordered. Take the first row that fits.
- **The repository wins:** reuse what already exists on a row before adding to it.
- **No second way:** no other UI framework, state store, package pipeline or services layer beside what exists. A technology with no page: follow the repository.
