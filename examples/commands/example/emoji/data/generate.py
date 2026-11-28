"""Regenerates emoji.tsv, the Item lines listed by example/emoji.

Each line is `spout/copy-to-clipboard<TAB>title<TAB>keywords<TAB>emoji`.
Titles and keywords come from the English CLDR annotations, the source
Raycast's emoji search also uses, so words such as "lol", "+1" or "ship" find
an emoji. The Unicode name is added to the keywords, and is the title for the
few characters CLDR does not annotate.

Only single-code-point emoji are covered: Python's unicodedata has no emoji
property and no names for multi-code-point sequences such as flags, skin
tones or family groups.

A symbol gets the emoji variation selector (VS16) only when Unicode lists an
emoji variation sequence for it. VS16 after any other symbol is not a valid
sequence: terminals draw it one cell wide but measure it differently, which
misaligns rows.

The annotations and the variation sequences are downloaded from pinned CLDR
and Unicode releases each time this runs; Spout itself only reads emoji.tsv.
"""
import json
import pathlib
import unicodedata
import urllib.request

CLDR_VERSION = "49.0.0"
CLDR_URL = (
    "https://raw.githubusercontent.com/unicode-org/cldr-json/"
    f"{CLDR_VERSION}/cldr-json/cldr-annotations-full/annotations/en/annotations.json"
)

RANGES = [
    (0x2600, 0x27BF),    # miscellaneous symbols, dingbats
    (0x1F300, 0x1F5FF),  # symbols and pictographs
    (0x1F600, 0x1F64F),  # emoticons
    (0x1F680, 0x1F6FF),  # transport and map
    (0x1F900, 0x1F9FF),  # supplemental symbols and pictographs
    (0x1FA70, 0x1FAFF),  # symbols and pictographs extended-A
]
UNICODE_VERSION = "17.0.0"
VARIATION_SEQUENCES_URL = (
    f"https://www.unicode.org/Public/{UNICODE_VERSION}/ucd/emoji/emoji-variation-sequences.txt"
)

VARIATION_SELECTOR_16 = "️"  # asks for emoji rather than text presentation

with urllib.request.urlopen(CLDR_URL) as resp:
    # CLDR keys are the bare characters, without a variation selector.
    annotations = json.load(resp)["annotations"]["annotations"]

with urllib.request.urlopen(VARIATION_SEQUENCES_URL) as resp:
    # Lines look like "2600 FE0F  ; emoji style; # (1.1) BLACK SUN WITH RAYS".
    emoji_style = {
        int(line.split()[0], 16)
        for line in resp.read().decode("utf-8").splitlines()
        if "FE0F" in line.split(";")[0] and not line.startswith("#")
    }

lines = []
annotated = 0
for start, end in RANGES:
    for cp in range(start, end + 1):
        char = chr(cp)
        name = unicodedata.name(char, "").lower()
        if not name or unicodedata.category(char) != "So":
            continue
        cldr = annotations.get(char, {})
        title = (cldr.get("tts") or [name])[0]
        words = list(cldr.get("default", []))
        if name != title:
            words.append(name)
        annotated += bool(cldr)
        emoji = char + (VARIATION_SELECTOR_16 if cp in emoji_style else "")
        lines.append(f"spout/copy-to-clipboard\t{emoji}  {title}\t{' '.join(words)}\t{emoji}\n")

out = pathlib.Path(__file__).with_name("emoji.tsv")
out.write_text("".join(lines), encoding="utf-8")
print(f"wrote {len(lines)} emoji ({annotated} with CLDR keywords) to {out}")
