package main

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"context"
	"io"
	"regexp"
	"testing"
)

func numberedFixture(t *testing.T) []byte {
	t.Helper()
	doc := `<document><body>
 <p><pPr><numPr><ilvl val="0"/><numId val="7"/></numPr></pPr><r><t>First</t></r></p>
 <p><pPr><numPr><ilvl val="1"/><numId val="7"/></numPr></pPr><r><t>Nested</t></r></p>
 <p><pPr><numPr><ilvl val="1"/><numId val="7"/></numPr></pPr><r><t>Nested again</t></r></p>
 <p><pPr><numPr><ilvl val="0"/><numId val="7"/></numPr></pPr><r><t>Second</t></r></p>
 <p><pPr><numPr><ilvl val="1"/><numId val="7"/></numPr></pPr><r><t>Restart nested</t></r></p>
 <p><pPr><numPr><ilvl val="0"/><numId val="8"/></numPr></pPr><r><t>Other list</t></r></p>
 <p><pPr><numPr><ilvl val="0"/><numId val="9"/></numPr></pPr><r><t>Bullet</t></r></p>
 </body></document>`
	numbering := `<numbering><abstractNum abstractNumId="1">
 <lvl ilvl="0"><start val="1"/><numFmt val="decimal"/><lvlText val="%1."/><pPr><ind left="720" hanging="360"/></pPr></lvl>
 <lvl ilvl="1"><start val="1"/><numFmt val="lowerLetter"/><lvlText val="%1.%2)"/><pPr><ind left="1440" hanging="360"/></pPr></lvl>
 </abstractNum><abstractNum abstractNumId="2"><lvl ilvl="0"><numFmt val="bullet"/><lvlText val="•"/><pPr><ind left="720" hanging="360"/></pPr></lvl></abstractNum>
 <num numId="7"><abstractNumId val="1"/></num><num numId="8"><abstractNumId val="1"/><lvlOverride ilvl="0"><startOverride val="5"/></lvlOverride></num><num numId="9"><abstractNumId val="2"/></num></numbering>`
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, content := range map[string]string{"word/document.xml": doc, "word/numbering.xml": numbering} {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = io.WriteString(w, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
func TestNumberedListsAndNestedRestart(t *testing.T) {
	d, err := parseDOCX(numberedFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"1.", "1.a)", "1.b)", "2.", "2.a)", "5.", "•"}
	for i, label := range want {
		p := d.Blocks[i].Paragraph
		if p.NumberLabel != label {
			t.Errorf("paragraph %d: got %q want %q", i, p.NumberLabel, label)
		}
		if p.Left == 0 || p.FirstLine >= 0 {
			t.Errorf("paragraph %d: invalid numbering indentation: %+v", i, p)
		}
	}
}
func TestNumberedListProducesPDF(t *testing.T) {
	pdf, err := (goEngine{}).Convert(context.Background(), "list.docx", numberedFixture(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatal("expected PDF")
	}
	if !bytes.Contains(pdfTextStreams(t, pdf), []byte{0, '1', 0, '.'}) {
		t.Fatal("first list marker is absent from PDF text streams")
	}
}
func pdfTextStreams(t *testing.T, pdf []byte) []byte {
	t.Helper()
	var out []byte
	re := regexp.MustCompile(`(?s)stream\r?\n(.*?)\r?\nendstream`)
	for _, stream := range re.FindAllSubmatch(pdf, -1) {
		zr, e := zlib.NewReader(bytes.NewReader(stream[1]))
		if e != nil {
			continue
		}
		data, e := io.ReadAll(zr)
		zr.Close()
		if e != nil {
			t.Fatal(e)
		}
		if bytes.Contains(data, []byte(" Tj")) {
			out = append(out, data...)
		}
	}
	return out
}
