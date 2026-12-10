"""Régénère admin/theme/lettrine.css depuis design/design-system/tokens.json.
Usage : python3 tools/gen_theme.py (depuis la racine du kit ou du dépôt)."""
import json, pathlib
ROOT = pathlib.Path(__file__).resolve().parent.parent
DS = ROOT / 'design/design-system'
# 2. Thème CSS pour l'admin (Tailwind 4 + shadcn/ui)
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
 * Lettrine — thème de l'admin (Tailwind CSS 4 + shadcn/ui)
 * Généré depuis design/design-system/tokens.json : ne pas modifier à la main,
 * relancer le générateur après toute modification des tokens.
 *
 * Usage : @import "tailwindcss"; @import "./lettrine.css";
 * Thème sombre : class="dark" ou data-theme="dark" sur <html>.
 * Densité compacte : data-density="compact" sur <html>.
 * Personnalisation client : surcharger UNIQUEMENT --primary (contraste >= 4.5:1 vérifié côté serveur).
 */

{chr(10).join(fontfaces)}

:root {{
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
  /* Un filet gauche coloré n'a jamais d'angle arrondi. */
  [data-rule-left] {{ border-radius: 0 !important; box-shadow: inset 3px 0 0 var(--primary); }}
}}
"""
(ROOT / 'admin/theme/lettrine.css').write_text(css)
print('admin/theme/lettrine.css régénéré')
