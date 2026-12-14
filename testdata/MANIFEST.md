# Test data

Fonts used by the tests: Liberation 2.1.5, unmodified, under the SIL Open Font
License 1.1 (`fonts/OFL.txt`). Source:
https://github.com/liberationfonts/liberation-fonts/files/7261482/liberation-fonts-ttf-2.1.5.tar.gz

| File | SHA-256 |
|---|---|
| `fonts/LiberationSans-Regular.ttf` | `76d04c18ea243f426b7de1f3ad208e927008f961dc5945e5aad352d0dfde8ee8` |
| `fonts/LiberationSans-Bold.ttf` | `788abee4c806d660e8aee46689dd8540cd4bb98da03dcc9d171ce3efd99a9173` |
| `fonts/LiberationSerif-Regular.ttf` | `058ea80864aef09a23f45cbec2bb5400bc3dfbdea01c3f10538a21fcb497fb74` |
| `fonts/LiberationMono-Regular.ttf` | `f2b83c763e8afd21709333370bed4774337fae82267937e2b5aea7e2fbd922c1` |
| `fonts/OFL.txt` | `93fed46019c38bbe566b479d22148e2e8a1e85ada614accb0211c37b2c61c19b` |

The Ahem test font (public domain; from the web-platform-tests repository,
https://github.com/web-platform-tests/wpt `fonts/Ahem.ttf`) has ascent 0.8 em and
descent 0.2 em, which the ruby and emphasis tests rely on.

| File | SHA-256 |
|---|---|
| `fonts/Ahem.ttf` | `b719ecb31c5b21fc573c03f6421c74ac63c271a5a3ff841e34f9705fb94b8448` |

Two subsets of Noto Color Emoji 2.057 (https://github.com/googlefonts/noto-emoji,
commit `fc4ca365e7c2`, Copyright 2022 Google Inc.), under the SIL Open Font
License 1.1 (`fonts/OFL-NotoColorEmoji.txt`). They are cut with `pyftsubset` from
`Noto-COLRv1.ttf` (SHA-256 `b8e25ea68db82f9e4d0aee921f4420be2be39887bd5c893a2ad98710531f9d0c`)
and `NotoColorEmoji.ttf` (SHA-256 `15671215ab769fdc7162a045d56fd7d7e477c51b04e6b3c761d914d8fdd6cc44`)
keeping U+0031, U+0041, U+2764, U+FE0F, U+200D, U+20E3, U+1F600, U+1F1FA,
U+1F1F8, U+1F468, U+1F469, U+1F467, U+1F44D, U+1F3FD, U+1F3F4 and the tag
characters U+E0067, E0062, E0065, E006E and E007F, with `--layout-features='*'
--glyph-names --no-hinting`.

| File | SHA-256 |
|---|---|
| `fonts/NotoColorEmoji-COLRv1-subset.ttf` (COLR version 1 and CPAL) | `b1793bfe7f41a86850d77719de78ddd7f6b67a8eaae3dba538a233834242d36b` |
| `fonts/NotoColorEmoji-CBDT-subset.ttf` (CBDT and CBLC, no outlines) | `19713aff734f0e3628481f192db1bf9d7a0f07148ab547e369d636d1fbd43c54` |
| `fonts/OFL-NotoColorEmoji.txt` | `449a17b681237e9c6dec29ce55a3988d2a0c1871e737ccb01ff78b4622c215cf` |

## Border shades

`border_shades.csv` is a table we generated: one row per colour (a gray ramp, three
single-channel ramps and a seeded random set, 1,040 in all), giving the colour and the
two shades a browser painted for an `outset` border of it (light on the top edge, dark
on the bottom edge), read from a screenshot, as `#rrggbb` without the hash.

| File | SHA-256 |
|---|---|
| `border_shades.csv` | `c3dfd74e5fa5eebe3b61b2c56d2d99870528efc2affa2b221661b039a121ee95` |

## Noto Sans CJK subset

`fonts/NotoSansCJKjp-Regular-subset.otf` is a subset of Noto Sans CJK JP 2.004
(https://github.com/notofonts/noto-cjk, Copyright 2014-2021 Adobe), under the
SIL Open Font License 1.1 (`fonts/OFL-NotoSansCJK.txt`). It keeps a few
hundred characters (kana, a handful of ideographs and Latin letters) with the
upstream vertical metrics: ascent 1.16 em and descent 0.288 em, a content area
taller than the em, which the emphasis and ruby tests rely on. It has no U+25CF.

| File | SHA-256 |
|---|---|
| `fonts/NotoSansCJKjp-Regular-subset.otf` | `62cc6262fb7368520eb169702bd54cbd8eaef7fefec9efbd6cfe66779f2b1b4d` |
| `fonts/OFL-NotoSansCJK.txt` | `6a73f9541c2de74158c0e7cf6b0a58ef774f5a780bf191f2d7ec9cc53efe2bf2` |
