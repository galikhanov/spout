"""Regenerates emoji.tsv, the item lines listed by example/emoji.

Only single-code-point emoji are covered: Python's unicodedata has no emoji
property and no names for multi-code-point sequences such as flags, skin
tones or family groups.
"""
import pathlib
import unicodedata

RANGES = [
    (0x2600, 0x27BF),    # miscellaneous symbols, dingbats
    (0x1F300, 0x1F5FF),  # symbols and pictographs
    (0x1F600, 0x1F64F),  # emoticons
    (0x1F680, 0x1F6FF),  # transport and map
    (0x1F900, 0x1F9FF),  # supplemental symbols and pictographs
    (0x1FA70, 0x1FAFF),  # symbols and pictographs extended-A
]
VARIATION_SELECTOR_16 = "️"  # asks for emoji rather than text presentation

lines = []
for start, end in RANGES:
    for cp in range(start, end + 1):
        name = unicodedata.name(chr(cp), "")
        if not name or unicodedata.category(chr(cp)) != "So":
            continue
        emoji = chr(cp) + (VARIATION_SELECTOR_16 if cp < 0x1F000 else "")
        lines.append(f"spout/copy\t{emoji}  {name.lower()}\t{emoji}\n")

out = pathlib.Path(__file__).with_name("emoji.tsv")
out.write_text("".join(lines), encoding="utf-8")
print(f"wrote {len(lines)} emoji to {out}")
