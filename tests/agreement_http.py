"""Run against a local API, using curl and Poppler's pdftotext."""
import subprocess
import sys
from pathlib import Path
from xml.etree import ElementTree

root = Path(__file__).resolve().parents[1]
fixture = root / "examples" / "mau-bien-ban-thoa-thuan.docx"
base_url = sys.argv[1] if len(sys.argv) > 1 else "http://127.0.0.1:3000"
pdf = subprocess.check_output([
    "curl", "--fail", "--silent", "--show-error", "--max-time", "120",
    "-F", f"file=@{fixture}", f"{base_url.rstrip('/')}/convert",
])
assert pdf.startswith(b"%PDF-")
bbox = subprocess.check_output(["pdftotext", "-bbox", "-", "-"], input=pdf)
pages = ElementTree.fromstring(bbox).findall(".//{*}page")
assert len(pages) == 2, f"Expected 2 pages, got {len(pages)}"

words = [p.findall(".//{*}word") for p in pages]
page_text = [" ".join(w.text or "" for w in page_words) for page_words in words]
for fee in ("500.000", "800.000"):
    assert fee in page_text[0], f"Fee {fee} missing on page 1"
for caption in ("(ký, ghi rõ họ tên)", "(ký, đóng dấu)"):
    assert caption in page_text[1], f"Signature caption {caption} missing on page 2"

# The reference was exported with LibreOffice and Liberation Serif.
# A one-point tolerance accommodates minor differences in PDF text metrics.
dots = [w for w in words[0] if w.text == "…" * 25 + ".."]
assert len(dots) == 4, f"Expected four intact fill-in lines, got {len(dots)}"
for word in dots:
    for attr, reference in (("xMin", 201.9), ("xMax", 533.4)):
        measured = float(word.attrib[attr])
        assert abs(measured - reference) < 1, f"{attr}: {measured}, expected {reference}"
# Compare representative text boxes against the reference PDF in points.
# This catches vertical drift even if the same words remain on the same page.
for page_index, label, expected_x, expected_y in [
    (0, "KH", 496.4, 35.8),
    (0, "BIÊN", 223.0, 125.2),
    (0, "2015;", 488.6, 167.4),
    (0, "Điều", 85.2, 587.7),
    (0, "500.000", 321.5, 723.3),
    (0, "800.000", 321.5, 738.8),
    (1, "KH", 496.4, 35.8),
    (1, "Điều", 85.2, 196.3),
    (1, "(ký,", 149.1, 665.2),
    (0, "1", 308.9, 780.5),
    (1, "2", 308.9, 780.5),
]:
    candidates = [word for word in words[page_index] if word.text == label]
    assert candidates, f"{label} missing from page {page_index + 1}"
    word = candidates[0]
    for attr, expected in (("xMin", expected_x), ("yMin", expected_y)):
        actual = float(word.attrib[attr])
        assert abs(actual - expected) < 1.5, f"{label} {attr}: {actual}, expected {expected}"
for page_words in words:
    assert any(word.text == "KH" for word in page_words), "Missing running header"
assert any("luatsuhanhchinh.vn" in (word.text or "") for word in words[1]), "Missing hyperlink text"
print("OK: layout landmarks, headers, hyperlink, fee table and signatures")
