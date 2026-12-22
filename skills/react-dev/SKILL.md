---
name: react-dev
description: React conventions for this Rails and Inertia app, covering where pages, components, state, hooks, and forms belong. Use when building or refactoring React pages, components, or hooks, writing Inertia controllers or forms, or deciding where React state or logic belongs.
---

# React Dev

Rails owns data, routing, and validation. React renders the page and owns what happens in the browser. Write ordinary React: data goes down as props, events come up as callbacks.

## Where code goes

Paths are relative to `app/frontend`, except `test/javascript`.

| Folder | Contents |
|--------|----------|
| `pages/<controller>/<action>.jsx` | One page per Rails action, registered in `inertia.jsx` |
| `layouts/` | The shell around every page. It stays mounted between visits |
| `components/<resource>/` | Parts of a page |
| `components/ui/` | shadcn primitives with no knowledge of the app |
| `hooks/` | Reused stateful logic, or self-contained browser logic such as timers and media queries |
| `lib/` | Plain functions without React, with tests in `test/javascript` |

Import across folders with `@/`.

## Components

- A page takes its Rails props as arguments and passes each component what it needs.
- Keep state in the component that uses it. If two components need it, move it to their closest parent.
- Read `usePage()` in any component for shared data such as `labels`, and for `flash`. Pass everything else as props.
- Do not add a context, store, or container component to avoid passing props through one or two levels.
- Do not move a component's body into a hook that only that component calls.
- Calculate derived values during render. Use `useMemo` only for expensive work.
- Load a large library with `lazy` when only one part of one page needs it.

## Forms

- Use `useForm` and submit with `form.post`, `form.put`, and so on. `<Form>` is enough when nothing reads the values while the user types.
- Rails validates. Show `form.errors.<field>` beside the field with `FieldError`, and clear it with `form.clearErrors(field)` on edit.
- Do not repeat model validations in JavaScript.
- While `processing`, disable the submit button and make inputs `readOnly`. A disabled input cannot receive focus when the errors arrive.
- Do not give `useForm` a remember key when the form holds a secret. Remembered data goes into browser history.

## Rails side

- `render inertia: { ... }` picks the page from the controller and action. Name the page only when another action renders it.
- Every prop is visible in the browser. Select attributes with `as_json(only: ...)`.
- On invalid input, redirect with `inertia: { errors: ... }`, one string per field.
- Send one-time or secret values with `flash.now.inertia[...]`. Inertia keeps flash out of browser history, and `now` keeps it out of the session.
- Do not add a JSON API or fetch in `useEffect` for data a page can receive as props. Use `useHttp` for an endpoint that is not a page.

## Styling

- Check `components/ui` first, then run `bunx shadcn@latest add <component>`.
- Style with Tailwind classes and theme tokens such as `bg-primary`, not raw colors. Define a missing token in `application.tailwind.css`.
- Use a component's `variant` and `size` before `className`. Merge conditional classes with `cn`.
