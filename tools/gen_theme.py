"""Regenerates admin/theme/rubrel.css from design/design-system/tokens.json.
Usage: python3 tools/gen_theme.py (from the root of the kit or the repository)."""
import json, pathlib
ROOT = pathlib.Path(__file__).resolve().parent.parent
DS = ROOT / 'design/design-system'
# 2. CSS theme for the admin (Tailwind 4 + shadcn/ui)
t = json.load(open(DS / 'tokens.json'))
toks = {x['name']: x['value'] for x in t['color']['tokens']}


def resolve(name, mode):
    v = toks[name]
    if isinstance(v, dict):
        v = v[mode]
    while isinstance(v, str) and v.startswith('{'):
        ref = toks[v[1:-1]]
        v = ref[mode] if isinstance(ref, dict) else ref
    return v


def block(mode):
    out = []
    for n, v in toks.items():
        raw = v[mode] if isinstance(v, dict) else v
        if isinstance(raw, str) and raw.startswith('{'):
            out.append(f'  --{n}: var(--{raw[1:-1]});')
        else:
            out.append(f'  --{n}: {raw};')
    return '\n'.join(out)


fams = t['type']['families']
fontfaces = []
for f in t['type']['fonts']:
    fontfaces.append(
        "@font-face {\n  font-family: \"%s\";\n  src: url(\"./fonts/%s\") format(\"woff2\");\n  font-weight: %s;\n  font-style: %s;\n  font-display: swap;\n}"
        % (f['family'], f['file'].split('/')[-1], f['weight'], f.get('style', 'normal')))

spacing = '\n'.join(f"  --{x['name']}: {x['value']};" for x in t['spacing']['tokens'])
radius = '\n'.join(f"  --{x['name']}: {x['value']};" for x in t['radius']['tokens'])
size = '\n'.join(f"  --{x['name']}: {x['value']};" for x in t['size']['tokens'])
sh = t['shadow']['tokens'][0]['value']
types = []
for g in t['type']['groups']:
    for s in g['styles']:
        types.append(f"  --text-{s['name']}: {s['fontSize']};\n  --text-{s['name']}--line-height: {s['lineHeight']};")
theme_colors = '\n'.join(f'  --color-{n}: var(--{n});' for n in toks)

css = f"""/*
 * Rubrel — admin theme (Tailwind CSS 4 + shadcn/ui)
 * Generated from design/design-system/tokens.json: do not edit by hand,
 * rerun the generator after any change to the tokens.
 *
 * Usage: @import "tailwindcss"; @import "./rubrel.css";
 * Dark theme: class="dark" or data-theme="dark" on <html>; data-theme="light" keeps a part light.
 * Compact density: data-density="compact" on <html>.
 * Client customization: override ONLY --primary (contrast >= 4.5:1 checked on the server side).
 */

{chr(10).join(fontfaces)}

:root, [data-theme="light"] {{
{block('light')}
{spacing}
{radius}
{size}
  --radius: var(--radius-sm);
  --elevation-overlay: {sh['light']};
  --control-h: var(--control-height);
  --row-h: var(--row-height);
}}

.dark, [data-theme="dark"] {{
{block('dark')}
  --elevation-overlay: {sh['dark']};
}}

[data-density="compact"] {{
  --control-h: var(--control-height-compact);
  --row-h: var(--row-height-compact);
}}

@theme inline {{
  --font-display: {fams['display']};
  --font-sans: {fams['sans']};
  --font-mono: {fams['mono']};
{theme_colors}
  --radius-none: 0px;
  --radius-xs: 2px;
  --radius-sm: 4px;
  --radius-md: 6px;
  --radius-lg: 8px;
  --shadow-overlay: var(--elevation-overlay);
{chr(10).join(types)}
}}

@layer base {{
  html {{ font-family: var(--font-sans); color: var(--foreground); background: var(--background); }}
  :focus-visible {{ outline: 2px solid var(--ring); outline-offset: 2px; }}
  /* Native controls (sliders, checkboxes, radios) take the brand's colour, not the browser's blue. */
  :root {{ accent-color: var(--primary); }}
  /* A colored left rule never has a rounded corner. */
  [data-rule-left] {{ border-radius: 0 !important; box-shadow: inset 3px 0 0 var(--primary); }}
}}
"""
(ROOT / 'admin/theme/rubrel.css').write_text(css)
print('admin/theme/rubrel.css regenerated')
