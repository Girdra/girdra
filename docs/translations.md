# Interface texts and languages

Every text of the interface lives in `frontend/src/locales/en.json`. English is the reference: another language may be
incomplete, and a missing message is displayed in English.

## Add a language

1. Copy `en.json` to `frontend/src/locales/<code>.json`, where `<code>` is a BCP 47 code such as `de` or `pt-BR`, and
   translate the values.
2. Add one line to `LANGUAGES` in `frontend/src/i18n/languages.ts`:

   ```ts
   { code: 'de', name: 'Deutsch', load: () => import('@/locales/de.json') },
   ```

Nothing else changes. The browser only downloads the language it needs. Girdra follows the language of the browser and
shows a selector in the profile panel as soon as there are several languages. Dates, numbers, amounts and sorting follow
the language too.

Run `pnpm check:i18n` in `frontend` to list the messages that are still missing.

## Write a message

- **Variables** are written `{name}`. Keep them all, in the order your language needs.
- **Plural forms** are separated by ` | `. The variable `count` chooses the form, in the order of the plural categories of the
  language: `one | other` in English, `one | few | many | other` in Polish. With fewer forms, the last one is used.
- **Special characters**: write `{'@'}` for `@` and `{'|'}` for `|`.
- **A message is a whole sentence.** Never build a sentence from several messages: word order changes between languages.

In the code:

```ts
import { t } from '@/i18n'

t('board.count', { count: items.length })
```

- Keys describe the use of the text (`board.count`), not its words. An unknown key fails `pnpm typecheck`.
- For a sentence that contains a link or another element, use `<MessageText message="…">` with one slot per variable.
- Dates, numbers, amounts and lists come from `frontend/src/i18n/format.ts`.
- Names given by people (spaces, lists, statuses, fields) are data: they are never translated.
- Addresses are the same in every language.

`pnpm check:i18n`, also part of `pnpm typecheck`, reports visible text written in the code, unknown or unused messages and wrong
variables. An `i18n-ignore` comment on a line skips the visible text check: keep it for technical values.

## Glossary

Use one word for one thing, in sentence case.

| Word | Meaning | Do not write |
| --- | --- | --- |
| Space | Top level of the hierarchy. | Workspace, project |
| Folder | Optional level inside a space. It groups lists. | Directory, group |
| List | Holds items, with its own statuses, fields and views. | Board, table |
| Item | One thing to follow in a list. An item inside another one is a sub-item. | Task, card, ticket |
| Item type | Kind of item, such as Task or Bug. | Category |
| Status | Step of an item in its list. | State, column |
| View | A way to display a list: List, Board, Table, Calendar or Cards. | Screen |
| Member | A person with access to the instance. | User, guest |
| Owner | The member who owns the instance. | Super administrator |
| Due date | Day an item is expected. | Deadline |
| Archive | Hide something that can be restored. | Delete, remove |
| Inbox | Place where notifications arrive. | Notification center |
