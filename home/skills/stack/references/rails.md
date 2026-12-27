# Rails

ERB, Turbo, Stimulus through importmap, Minitest; ViewComponent and Pundit where the project uses them. Thin controllers, rich models, no services. Folders mirror: route, controller, views, tests; model, policy, tests. Markup and scripts also follow [css](css.md).

## Routes

Only `resources` and `resource`, each with `only:`. No custom actions, `member`, `collection` or bare verb routes, except framework endpoints (health, PWA).

| Need | Route |
|---|---|
| A verb on a record | A noun: `resource :publication, only: %i[create destroy]`, with its own controller |
| A bulk action | A noun for the set: `resource :task_selection, only: :destroy`, ids in params |
| One of a kind | `resource :settings, only: %i[show update]` |
| Children | Nested, controllers under `scope module: :projects`; one level unless a parent is needed to load |
| A domain area | `namespace :billing` |

## Controllers

Load through the authorized parent, authorize, make one domain call, respond:

```ruby
module Projects
  class PublicationsController < BaseController
    def create
      authorize @project, :publish?
      @project.publish!
      redirect_to @project
    end
  end
end
```

- Shared loading: a private `set_<record>`, then the namespace's `BaseController` for what every controller there needs. Concerns only for request mechanics.
- One private `*_params` using `params.expect`, never `permit!`.
- Ownership lives in the path; filters, sorting and view state in the query. GETs never write.
- Success redirects. Invalid input re-renders with `:unprocessable_entity`. In-place changes use action-named streams (`update.turbo_stream.erb`) with the page's own partials.
- Coercion, fallbacks or many instance variables mean the model or the request is wrong: fix that. Split by use case, never by caller flag.

## Models

| Row | Use when | Where |
|---|---|---|
| 1. Method | Behavior of one record | The model |
| 2. Scope or class method | A query or bulk change on one model | The model |
| 3. Concern | One ability shared across domains | `app/models/concerns/<able>.rb` |
| 4. Plain object | A process with its own steps or state | `app/models/<domain>/<name>.rb`, beside the records |
| 5. Job | The same method, later | `app/jobs`, calling one model method |
| 6. `lib/` | No app model or product word in it | `lib/<mechanism>/` |

- Never `app/services`, `app/interactors` or `app/queries`.
- Transitions are guarded methods: `publish_now!` runs, `publish_later!` enqueues, when both exist.
- Mail, broadcasts, external calls and enqueues happen after commit. Callbacks only for local invariants. Product defaults are created by the use case, not by a callback.
- Store facts, derive shapes. Known settings are columns, choices with identity are child records, JSON only for opaque data. Never store a reference reachable through another.
- Statuses are strings with a constant on the model, never database enums.
- Drafts and previews are real unsaved models with nested attributes. A form object only when that cannot work.

## Permissions

- Deny by default; policies mirror models. Another verb is a named predicate (`publish?`); a noun resource with its own rules gets its own policy that delegates shared access. Lists use `policy_scope`.
- Always load through the parent (`@account.projects.find`), then authorize. Whatever changes state needs a write permission. Views ask the same predicates, but hiding a control is not protection.

## Migrations

- Every invariant lives in the database (null, unique, foreign key) and in the model.
- Data changes go in their own migration, apart from structure. With deployed data: expand, migrate, contract.
- Edit unshared migrations in place; add new ones to shared history. `db/schema.rb` changes only by migrating. Never reset a database without permission.

## Views

- Partials declare strict locals, live under the resource they render and serve both page and streams. Reused across resources: `app/views/shared`. One small value: a helper. Behavior every form needs: the form builder.
- Forms are native `form_with` with nested attributes, `_destroy` and the server's state; no copy in hidden fields or JavaScript.
- The theme is a user column rendered as the class on `<html>`.

## Tests

- Test models, policies, jobs and requests at the narrowest public boundary: saved state, status, redirect, permission, effects. Never rendered output, not even in request, mailer or component tests: no `assert_select`, no HTML parsing.
- Every bug gets one non-visual regression test. Stub only outside providers and time.
- When a test states the wanted behavior, fix the app. Never weaken it to pass.

Check: the project linter, `bin/rails zeitwerk:check` after moves, `bin/rails routes` after route changes, focused tests; full CI only before shipping.
