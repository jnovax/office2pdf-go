"""Compare a cropped DrawingML image to a same-font LibreOffice export.

Requires curl and pdftoppm. The image region is compared as a white-pixel mask
with a one-pixel tolerance; the rest of the document is not checked here.
"""
import gzip
import subprocess
import sys
import tempfile
import zipfile
from pathlib import Path

root = Path(__file__).resolve().parents[1]
base_url = sys.argv[1].rstrip("/") if len(sys.argv) > 1 else "http://127.0.0.1:3000"
mode = sys.argv[2] if len(sys.argv) > 2 else "none"
assert mode in ("none", "horizontal", "vertical"), f"Unknown flip mode: {mode}"
with tempfile.TemporaryDirectory() as directory:
    fixture = Path(directory) / "crop.docx"
    with zipfile.ZipFile(root / "tests/fixtures/docx_feature_test.docx") as src, zipfile.ZipFile(fixture, "w") as dst:
        for member in src.infolist():
            data = src.read(member.filename)
            if member.filename == "word/document.xml":
                assert b"<a:srcRect/>" in data
                data = data.replace(b"<a:srcRect/>", b'<a:srcRect l="25000" t="10000" r="10000" b="20000"/>', 1)
                if mode != "none":
                    start = data.index(b'<a:srcRect l="25000"')
                    transform = data.index(b"<a:xfrm>", start)
                    flip = b"flipH" if mode == "horizontal" else b"flipV"
                    data = data[:transform] + data[transform:].replace(b"<a:xfrm>", b'<a:xfrm ' + flip + b'="1">', 1)
            dst.writestr(member, data)
    pdf = subprocess.check_output(["curl", "--fail", "--silent", "--show-error", "--max-time", "120", "-F", f"file=@{fixture}", f"{base_url}/convert"])

ppm = subprocess.check_output(["pdftoppm", "-f", "1", "-l", "1", "-r", "100", "-singlefile"], input=pdf)
magic, dimensions, depth, pixels = ppm.split(b"\n", 3)
assert magic == b"P6" and depth == b"255"
width, height = map(int, dimensions.split())
assert (width, height) == (827, 1170) and len(pixels) == width * height * 3
x0, y0, crop_width, crop_height = 299, 138, 229, 154
rows = []
for y in range(y0, y0 + crop_height):
    bits = 0
    for x in range(x0, x0 + crop_width):
        offset = (y * width + x) * 3
        red, green, blue = pixels[offset:offset + 3]
        bits = (bits << 1) | (299 * red + 587 * green + 114 * blue > 225000)
    rows.append(bits)

baseline_name = "crop-reference-mask.bin.gz" if mode == "none" else f"crop-{mode}-reference-mask.bin.gz"
baseline = gzip.decompress((root / "tests/fixtures" / baseline_name).read_bytes())
stride = (crop_width + 7) // 8
assert len(baseline) == stride * crop_height
reference = [int.from_bytes(baseline[i:i + stride], "big") for i in range(0, len(baseline), stride)]


def unmatched(source, target):
    total = 0
    for y, row in enumerate(source):
        covered = 0
        for other in target[max(0, y - 1):min(len(target), y + 2)]:
            covered |= other | (other << 1) | (other >> 1)
        total += (row & ~covered).bit_count()
    return total


for name, source, target in (("missing", reference, rows), ("extra", rows, reference)):
    count = unmatched(source, target)
    total = sum(row.bit_count() for row in source)
    assert total > 1000 and count <= total * 0.02, f"{name}: {count}/{total} pixels differ"
    print(f"{name}: {count}/{total} pixels differ")
