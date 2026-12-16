# 0086. Admin interface on shadcn/ui, built on Base UI

- Status: Proposed
- Date: 2026-12-16
- Deciders: Olivier
- Target version: MVP
- Supersedes: [0060](0060-admin-design-language.md) (components and motion; its type, spacing, colour and
  layout scales stay)
- Refines: [0028](0028-admin-react-inertia-shadcn-ui-lucide-icons.md), [0046](0046-admin-sessions-and-admin-app.md)

## Context

ADR 0060 kept native controls on a hand-made class contract, to stay inside small size budgets. The owner
judged the result too raw and asked for ready-made components: the shadcn/ui ADR 0028 had chosen and 0046
had not yet set up.

## Decision

- The admin uses the shadcn/ui components, copied into `admin/src/components/ui` as the project's own code
  (`components.json`, style `base-nova`), on the tokens of `theme/rubrel.css` and lucide icons.
- The primitives are **Base UI**, one of the two libraries shadcn builds on, not Radix: every Radix overlay
  pulls `tslib` (licence 0BSD), which `harness/licenses-allowlist.txt` does not list, and the gate is not
  changed for it. For the same reason `cmdk` (it depends on Radix Dialog) is not used: the command palette
  keeps its WAI-ARIA combobox inside a shadcn dialog.
- The vendored files are edited for the brand: tokens only, no blur, shadow only on floating surfaces
  (`shadow-overlay`), 36 px controls, the global focus outline, names from the translation files.
- **Motion that only moves** (amended on 2026-12-16; it replaces "no motion"). No animation or transition in
  the vendored components. The admin's stylesheet adds short entrances (a screen rises a few pixels, a dialog
  or menu grows from 97%) and a pulse on loading placeholders, all under
  `prefers-reduced-motion: no-preference`. Text never fades and no colour is animated, so an accessibility
  check reads nothing half way.
- **Dark mode** still follows `prefers-color-scheme`: the admin's entry sets the `.dark` class from it, and
  Tailwind's `dark:` variant reads that class. The demo page stays light.
- A native `<select>` (shadcn `NativeSelect`) stays for lists of values. Confirmations are a shadcn alert
  dialog, fetched when first needed, in place of `window.confirm`.
- **The editor.** Its panels, dialogs and tab strips use the shadcn inputs, buttons, checkboxes, switch, dialog
  and tabs. The canvas is not restyled.

## Open questions

These are not converted yet; each needs a decision.

- The editor's keyboard widgets (block toolbar menus, block and slash menus, inserter list, list view,
  segmented choices, swatches) are still the project's own WAI-ARIA code on the same tokens. They carry editor
  keyboard behaviour that a generic menu does not, and would add Base UI to the editor's first chunks.
- There are no toasts: what an action did is said in place, in a `role="status"` line. A toast beside it would
  be announced twice unless the line goes.
- The field help tooltip stays custom: it must keep its hover, focus, pin and Escape behaviour (WCAG 1.4.13).

## Consequences

- One Tailwind utility sheet and Base UI chunks: several budgets of `admin/.size-limit.json` rise, and one is
  added for the shared primitives. The stylesheets the utilities replaced leave the file. The editor's payload
  budget is unchanged.
- On a phone the navigation is a sheet opened by a button.
- A component is updated by copying it again from the registry and re-applying the brand edits.
- If 0BSD is ever allowed by its own decision, Radix and `cmdk` become possible; nothing here requires it.
