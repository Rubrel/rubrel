# HelpHint

**?** button placed to the right of a label, which opens a contextual help bubble (shadcn/ui `Popover`) fed by the help API.

- The content comes from the help entry linked to the field key (`field.seo.description`), provided by a module and overridable by the agency for each site.
- The bubble starts with a small drop cap (Bodoni Moda Bold, `lettrine` color): it is the signature of Rubrel help.
- Optional example in a `surface-100` inset; bubble footer with the help source and a link to the full help panel (`cinabre-strong`, underlined).
- Width 340 px, radius `radius-md`, shadow `shadow-overlay`. Opens on click and from the keyboard (Enter, Space), closes with Esc.
- No hover tooltip for help: content that must be read stays open until it is closed.
