"""Compare rasterized agreement pages with a same-font LibreOffice reference.

Requires curl and Poppler's pdftoppm. Differences within two pixels are ignored
to allow for small font and geometry variations. The remaining unmatched ink is
limited to 1.5% independently in both directions, so missing and added marks
are caught.
"""
import gzip
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
BASE_URL = sys.argv[1] if len(sys.argv) > 1 else "http://127.0.0.1:3000"


def bitmap(data):
    magic, dimensions, pixels = data.split(b"\n", 2)
    assert magic == b"P4", "Expected a binary PBM image"
    width, height = map(int, dimensions.split())
    stride = (width + 7) // 8
    assert len(pixels) == stride * height, "Unexpected bitmap length"
    rows = [int.from_bytes(pixels[i:i + stride], "big") for i in range(0, len(pixels), stride)]
    return width, height, rows


def unmatched(source, target, radius):
    total = 0
    for y, row in enumerate(source):
        covered = 0
        for other in target[max(0, y - radius):min(len(target), y + radius + 1)]:
            for shift in range(-radius, radius + 1):
                covered |= other << shift if shift >= 0 else other >> -shift
        total += (row & ~covered).bit_count()
    return total


pdf = subprocess.check_output([
    "curl", "--fail", "--silent", "--show-error", "--max-time", "120",
    "-F", f"file=@{ROOT / 'examples/mau-bien-ban-thoa-thuan.docx'}",
    f"{BASE_URL.rstrip('/')}/convert",
])
assert pdf.startswith(b"%PDF-")
for page in (1, 2):
    expected = bitmap(gzip.decompress((ROOT / f"tests/fixtures/agreement-reference-page{page}.pbm.gz").read_bytes()))
    actual = bitmap(subprocess.check_output([
        "pdftoppm", "-f", str(page), "-l", str(page), "-r", "100", "-mono", "-singlefile"
    ], input=pdf))
    assert actual[:2] == expected[:2], f"Page {page}: dimensions differ"
    for name, source, target in (("missing", expected[2], actual[2]), ("extra", actual[2], expected[2])):
        ink = sum(row.bit_count() for row in source)
        count = unmatched(source, target, 2)
        assert count <= ink * 0.015, f"Page {page}: {name} ink {count}/{ink} exceeds 1.5%"
        print(f"Page {page}: {name} ink {count}/{ink}")
