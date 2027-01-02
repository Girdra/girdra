# Design charter

Girdra is a tool for people who work in IT. The interface is sober, lean and dense, in the spirit of Linear and Macro:
the content comes first and the interface stays out of the way. The website follows the same charter.

The references are Linear and Macro: near-black surfaces, white text, hairlines, and no brand colour at all.

## Principles

- **Neutral first.** Surfaces and text are greys. Colour carries meaning, never decoration.
- **Monochrome.** There is no accent colour. The primary action is the inverse of the page (black on light, white on dark); selection and focus are neutral. Colour is kept for status and type, from the label palette.
- **Hairlines, not shadows.** Depth comes from 1px borders. A shadow only lifts a floating layer (menu, dialog).
- **Dense and calm.** Rows are 40px, controls 28 to 36px, body text 14px. Nothing moves for more than 150ms.
- **Keyboard first.** Every action has a visible focus and, when frequent, a shortcut shown with `Kbd`.
- **Never colour alone.** A status has its own shape (`StatusIcon`) and a label.
- **Light icons.** Icons are thin strokes that sit behind the text. An active state (pinned, favorite, urgent) uses the filled drawing.

## Icons

The icons are [Phosphor](https://phosphoricons.com) (MIT licence), in the `light` weight. Import them from
`@/components/icons`: that generated file is the only place that decides which drawing each name shows.

```vue
<Pin class="size-4" aria-hidden="true" />
<Pin class="size-4" weight="fill" aria-hidden="true" />
```

- Size them with the `size-*` classes: `size-4` (16px) by default, `size-3.5` in dense rows.
- Pass `weight="fill"` for an active state. Never use colour alone to show it.
- The shapes of the statuses are drawn by hand (`StatusIcon`), not taken from the set.
- To add an icon, add it to the table of `frontend/scripts/generate-icons.mjs` and run `pnpm icons` in `frontend/`: the script writes the
  module from the Phosphor drawings (`@phosphor-icons/core`, a development dependency).

## Tokens

All values live in [`frontend/src/style.css`](../frontend/src/style.css), in three layers: raw `--color-*` tokens, the
shadcn-vue aliases (`--background`, `--primary`…), and the Tailwind names (`bg-surface`, `text-fg-secondary`…).
Use the names, never a raw colour. `designTokens.test.ts` checks the contrast (WCAG AA) of every text and label pair.

| Role     | Tokens                                                                              |
| -------- | ----------------------------------------------------------------------------------- |
| Surfaces | `bg-app`, `bg-sidebar`, `bg-subtle`, `bg-hover`, `bg-selected`                      |
| Text     | `text-foreground`, `text-fg-secondary`, `text-fg-tertiary`, `text-fg-brand`         |
| Borders  | `border` (default), `border-line-subtle`, `border-line-strong`, `border-line-brand` |
| Accent   | `bg-brand`, `text-fg-brand`, focus ring `shadow-focus`                              |
| Labels   | `tag-*` (brand, blue, cyan, green, amber, orange, red, pink, slate)                 |

- **Type.** Inter, and Geist Mono for identifiers (`GIR-42`) and code. Public pages (portal, website) set their main title in Instrument Serif (`font-display`), in the spirit of Macro; the application itself stays in Inter. Use the `ds-*` text styles
  (`ds-title-md`, `ds-heading`, `ds-body`, `ds-body-sm`, `ds-caption`, `ds-overline`), not ad hoc sizes.
- **Radius.** 6px for controls, rows and panels (`rounded-md`, `rounded-lg`); pills only for status labels.
- **Spacing.** A 4px grid. Pages are at most `max-w-4xl` for reading and lists.
- **Elevation.** Flat (`shadow-xs` is none), `shadow-sm` for a raised control, `shadow-md` and `shadow-lg` for floating layers.

## Components

Business components are in `frontend/src/components/ds`, base controls in `components/ui`. The design system view
(`/design-system`, development only) shows them all in light and dark.

`PageHeader`, `ListRow` and `FilterChip` are the building blocks of the list pages, the portal included. Reuse them
before writing a new one; a new component goes to the design system view in the same change.

## Do and don't

- Do use one primary button per view, and outline or ghost for the rest.
- Do keep labels short and sentence case; interface texts stay in `frontend/src/locales`.
- Don't add an accent colour, a gradient, a coloured background for a whole page, or a shadow on a card.
- Don't nest cards, and don't use a colour without a shape or a label next to it.
