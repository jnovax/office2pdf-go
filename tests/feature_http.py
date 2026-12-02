"""Check a multi-section DOCX with emoji through the HTTP API and Poppler."""
import re
import subprocess
import sys
from pathlib import Path
from xml.etree import ElementTree

root = Path(__file__).resolve().parents[1]
fixture = root / "tests" / "fixtures" / "docx_feature_test.docx"
base_url = sys.argv[1].rstrip("/") if len(sys.argv) > 1 else "http://127.0.0.1:3000"
pdf = subprocess.check_output([
    "curl", "--fail", "--silent", "--show-error", "--max-time", "120",
    "-F", f"file=@{fixture}", f"{base_url}/convert",
])
assert pdf.startswith(b"%PDF-")
info = subprocess.check_output(["pdfinfo", "-f", "1", "-l", "15", "-"], input=pdf).decode()
assert re.search(r"Pages:\s+15\b", info), info
assert re.search(r"Page\s+14 size:\s+841\.9\d* x 595\.3\d* pts", info), info
text = subprocess.check_output(["pdftotext", "-layout", "-", "-"], input=pdf).decode()
pages = text.split("\f")
assert "DOCX → PDF Feature Test | Trang 2" in pages[1]
assert re.search(r"\b2\s*/\s*15\b", pages[1]), "Page 2 footer must contain 2 / 15"
assert re.search(r"Đây là trang số\s+10\s+trong tổng số\s+15\s+trang", pages[9]), "Missing page fields in body"
for note in ("Đây là footnote mẫu số 1", "Footnote thứ hai", "Ghi chú cuối trang thứ ba"):
    assert note in pages[10], f"Missing footnote on page 11: {note}"
for marker in ("đây1,", "mại2.", "trọng3"):
    assert marker in pages[10], f"Missing footnote reference on page 11: {marker}"
for emoji in ("😀", "🚀", "📄", "✅", "🔧", "📊"):
    assert emoji in text, f"Missing selectable emoji {emoji}"
for name, date in (("Nguyễn Văn An", "31/07/2026"), ("Trần Thị Bình", "15/08/2026"), ("Lê Hoàng Cường", "01/09/2026")):
    assert any(name in line and date in line for line in pages[11].splitlines()), f"Right tab wrapped: {name}"
bbox = subprocess.check_output(["pdftotext", "-f", "13", "-l", "13", "-bbox", "-", "-"], input=pdf)
words = ElementTree.fromstring(bbox).findall(".//{*}word")
body = [word for word in words if 65 < float(word.attrib["yMin"]) < 400]
assert body and max(float(word.attrib["xMax"]) for word in body) < 290, "Section 13 text exceeds first column"
print("OK: 15 pages, landscape section, headers, footnotes and selectable emoji")
