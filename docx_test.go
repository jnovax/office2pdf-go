package main

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestAgreementTableGrid(t *testing.T) {
	b, err := os.ReadFile("examples/mau-bien-ban-thoa-thuan.docx")
	if err != nil {
		t.Fatal(err)
	}
	d, err := parseDOCX(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Tables) != 4 {
		t.Fatalf("got %d tables", len(d.Tables))
	}
	table := d.Tables[0]
	if len(table.Grid) != 7 || table.Indent != -34 {
		t.Fatalf("unexpected table grid: %+v", table)
	}
	if table.Rows[0].Before != 1 || table.Rows[2].Cells[2].Span != 4 {
		t.Fatalf("grid offsets or merged cells missing: %+v", table.Rows)
	}
}

func TestAgreementRetainsHeaderHyperlinkAndExplicitBoldOff(t *testing.T) {
	b, err := os.ReadFile("examples/mau-bien-ban-thoa-thuan.docx")
	if err != nil {
		t.Fatal(err)
	}
	d, err := parseDOCX(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Header) == 0 || len(d.Header[0].Runs) == 0 || d.Header[0].Runs[0].Text != "KH 02-6" {
		t.Fatalf("missing header: %+v", d.Header)
	}
	foundLink, foundUnbold := false, false
	for _, block := range d.Blocks {
		if block.Paragraph == nil {
			continue
		}
		for _, run := range block.Paragraph.Runs {
			if strings.Contains(run.Text, "luatsuhanhchinh.vn") {
				foundLink = true
			}
			if strings.Contains(run.Text, "Người đại diện") && !run.Bold {
				foundUnbold = true
			}
		}
	}
	if !foundLink || !foundUnbold {
		t.Fatalf("link=%v bold off=%v", foundLink, foundUnbold)
	}
}

func TestAgreementTableBorders(t *testing.T) {
	b, err := os.ReadFile("examples/mau-bien-ban-thoa-thuan.docx")
	if err != nil {
		t.Fatal(err)
	}
	d, err := parseDOCX(b)
	if err != nil {
		t.Fatal(err)
	}
	if !d.Tables[2].Borders || d.Tables[3].Borders {
		t.Fatalf("fee table borders=%v, signature table borders=%v", d.Tables[2].Borders, d.Tables[3].Borders)
	}
}

func TestAgreementDefaultParagraphSpacingAndEmptySize(t *testing.T) {
	b, err := os.ReadFile("examples/mau-bien-ban-thoa-thuan.docx")
	if err != nil {
		t.Fatal(err)
	}
	d, err := parseDOCX(b)
	if err != nil {
		t.Fatal(err)
	}
	if d.Blocks[0].Paragraph.After != 0 || d.Blocks[3].Paragraph.After != 200 {
		t.Fatalf("default/explicit paragraph spacing: %d, %d", d.Blocks[0].Paragraph.After, d.Blocks[3].Paragraph.After)
	}
}

func TestAgreementDecorativeLine(t *testing.T) {
	b, err := os.ReadFile("examples/mau-bien-ban-thoa-thuan.docx")
	if err != nil {
		t.Fatal(err)
	}
	d, err := parseDOCX(b)
	if err != nil {
		t.Fatal(err)
	}
	p := d.Blocks[1].Paragraph
	if len(p.Shapes) != 1 || p.Shapes[0].Width != 139.05 {
		t.Fatalf("missing decorative line: %+v", p.Shapes)
	}
}

func TestParagraphStyleInheritanceAndExplicitOff(t *testing.T) {
	node, err := parseXML(strings.NewReader(`<p><pPr><pStyle val="Heading"/><rPr><sz val="30"/></rPr></pPr><r><t>Bold</t></r><r><rPr><b val="0"/></rPr><t>normal</t></r></p>`))
	if err != nil {
		t.Fatal(err)
	}
	styleNode, err := parseXML(strings.NewReader(`<rPr><b/><sz val="28"/></rPr>`))
	if err != nil {
		t.Fatal(err)
	}
	styles := map[string]paragraphStyle{"Heading": {run: styleNode}}
	p := parseParagraph(node, 0, styles)
	if len(p.Runs) != 2 || !p.Runs[0].Bold || p.Runs[1].Bold || p.Runs[0].Size != 28 || p.DefaultSize != 30 {
		t.Fatalf("style inheritance: %+v", p.Runs)
	}
}

func TestFootnotesAndReferencesAreParsed(t *testing.T) {
	b, err := os.ReadFile("tests/fixtures/docx_feature_test.docx")
	if err != nil {
		t.Fatal(err)
	}
	d, err := parseDOCX(b)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"1", "2", "3"} {
		paragraphs := d.Footnotes[id]
		if len(paragraphs) == 0 || paragraphs[0].Paragraph == nil || len(paragraphs[0].Paragraph.Runs) < 2 || !paragraphs[0].Paragraph.Runs[0].FootnoteMark || paragraphs[0].Paragraph.Runs[1].Text == "" {
			t.Fatalf("footnote %s not parsed: %+v", id, paragraphs)
		}
	}
	found := map[string]bool{}
	for _, b := range d.Blocks {
		if b.Paragraph != nil {
			for _, run := range b.Paragraph.Runs {
				if run.FootnoteID != "" {
					found[run.FootnoteID] = true
				}
			}
		}
	}
	if !found["1"] || !found["2"] || !found["3"] {
		t.Fatalf("missing references: %v", found)
	}
}

func TestTableHeaderFlagParsesOnAndOff(t *testing.T) {
	n, err := parseXML(strings.NewReader(`<tbl><tr><trPr><tblHeader/></trPr><tc><p/></tc></tr><tr><trPr><tblHeader val="0"/></trPr><tc><p/></tc></tr></tbl>`))
	if err != nil {
		t.Fatal(err)
	}
	table := parseTable(n, 0, nil)
	if len(table.Rows) != 2 || !table.Rows[0].RepeatHeader || table.Rows[1].RepeatHeader {
		t.Fatalf("header flags: %+v", table.Rows)
	}
}

func TestAgreementTableVerticalAlignment(t *testing.T) {
	b, err := os.ReadFile("examples/mau-bien-ban-thoa-thuan.docx")
	if err != nil {
		t.Fatal(err)
	}
	d, err := parseDOCX(b)
	if err != nil {
		t.Fatal(err)
	}
	if got := d.Tables[0].Rows[2].Cells[1].VerticalAlign; got != "center" {
		t.Fatalf("vertical alignment = %q", got)
	}
}

func TestExplicitZeroPageMarginsArePreserved(t *testing.T) {
	var input bytes.Buffer
	zw := zip.NewWriter(&input)
	w, err := zw.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.WriteString(w, `<document><body><p><r><t>Text</t></r></p><sectPr><pgSz w="11906" h="16838"/><pgMar left="0" right="0" top="0" bottom="0"/></sectPr></body></document>`)
	if err != nil {
		t.Fatal(err)
	}
	if err = zw.Close(); err != nil {
		t.Fatal(err)
	}
	d, err := parseDOCX(input.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	r, err := newRenderer(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	if r.left != 0 || r.right != 0 || r.top != 0 || r.bottom != 0 {
		t.Fatalf("zero margins changed: %+v", r)
	}
}

func TestContentControlPreservesBodyAndCellParagraphs(t *testing.T) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	w, err := z.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.WriteString(w, `<document><body><sdt><sdtContent><p><r><t>Wrapped paragraph</t></r></p><tbl><tblGrid><gridCol w="2000"/></tblGrid><tr><tc><sdt><sdtContent><p><r><t>Wrapped cell</t></r></p></sdtContent></sdt></tc></tr></tbl></sdtContent></sdt></body></document>`)
	if err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	d, err := parseDOCX(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Blocks) != 2 || d.Blocks[0].Paragraph == nil || d.Blocks[1].Table == nil {
		t.Fatalf("content blocks: %+v", d.Blocks)
	}
	ps := d.Blocks[1].Table.Rows[0].Cells[0].Paragraphs
	if len(ps) != 1 || len(ps[0].Runs) != 1 || ps[0].Runs[0].Text != "Wrapped cell" {
		t.Fatalf("content control in cell: %+v", ps)
	}
}

func TestRunPreservesImageBetweenText(t *testing.T) {
	node, err := parseXML(strings.NewReader(`<p><r><t>Before</t><drawing><inline><extent cx="914400" cy="457200"/><blip embed="rId1"/></inline></drawing><t>After</t></r></p>`))
	if err != nil {
		t.Fatal(err)
	}
	p := parseParagraph(node, 0, nil)
	if len(p.Runs) != 3 || p.Runs[0].Text != "Before" || p.Runs[1].ImageID != "rId1" || p.Runs[2].Text != "After" {
		t.Fatalf("run order: %+v", p.Runs)
	}
}

func TestHeaderImageUsesHeaderRelationship(t *testing.T) {
	files := map[string]string{
		"word/document.xml":            `<document><body><p><r><t>Body</t></r></p><sectPr><headerReference type="default" id="headerRel"/></sectPr></body></document>`,
		"word/_rels/document.xml.rels": `<Relationships><Relationship Id="headerRel" Target="header1.xml"/></Relationships>`,
		"word/header1.xml":             `<hdr><p><r><drawing><inline><extent cx="914400" cy="457200"/><blip embed="logo"/></inline></drawing></r></p></hdr>`,
		"word/_rels/header1.xml.rels":  `<Relationships><Relationship Id="logo" Target="media/logo.png"/></Relationships>`,
		"word/media/logo.png":          "image bytes",
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, data := range files {
		w, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = io.WriteString(w, data); e != nil {
			t.Fatal(e)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	doc, err := parseDOCX(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Header) != 1 || len(doc.Header[0].Runs) != 1 {
		t.Fatalf("header: %+v", doc.Header)
	}
	r := doc.Header[0].Runs[0]
	if r.ImageType != "PNG" || string(r.ImageData) != "image bytes" {
		t.Fatalf("header image not resolved: %+v", r)
	}
}

func TestDocumentSectionsKeepPageGeometry(t *testing.T) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	w, err := z.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.WriteString(w, `<document><body><p><pPr><sectPr><pgSz w="11906" h="16838"/><pgMar left="1440" right="1440" top="1440" bottom="1440"/></sectPr></pPr><r><t>Portrait</t></r></p><p><r><t>Landscape</t></r></p><sectPr><pgSz w="16838" h="11906"/><pgMar left="1440" right="1440" top="1440" bottom="1440"/></sectPr></body></document>`)
	if err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	doc, err := parseDOCX(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Sections) != 2 || doc.Sections[0].PageWidth != 11906 || doc.Sections[1].PageWidth != 16838 || !doc.Blocks[0].EndsSection {
		t.Fatalf("sections=%+v blocks=%+v", doc.Sections, doc.Blocks)
	}
	pdf, err := renderDOCX(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(regexp.MustCompile(`/Type\s*/Page\b`).FindAll(pdf, -1)); got != 2 {
		t.Fatalf("expected 2 pages, got %d", got)
	}
	if !bytes.Contains(pdf, []byte("595.30 841.90")) || !bytes.Contains(pdf, []byte("841.90 595.30")) {
		t.Fatalf("expected portrait and landscape MediaBox")
	}
	override, err := (goEngine{}).Convert(context.Background(), "sections.docx", buf.Bytes(), options{"paper": "letter", "landscape": true})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(override, []byte("792.00 612.00")) || bytes.Contains(override, []byte("841.90 595.30")) {
		t.Fatalf("paper override must apply to every section")
	}

}

func TestSectionHeadersChangeAndInherit(t *testing.T) {
	files := map[string]string{
		"word/document.xml":            `<document><body><p><pPr><sectPr><headerReference type="default" id="one"/></sectPr></pPr><r><t>First</t></r></p><p><pPr><sectPr><headerReference type="default" id="two"/></sectPr></pPr><r><t>Second</t></r></p><p><r><t>Third</t></r></p><sectPr/></body></document>`,
		"word/_rels/document.xml.rels": `<Relationships><Relationship Id="one" Target="header1.xml"/><Relationship Id="two" Target="header2.xml"/></Relationships>`,
		"word/header1.xml":             `<hdr><p><r><t>FIRST HEADER</t></r></p></hdr>`,
		"word/header2.xml":             `<hdr><p><r><t>SECOND HEADER</t></r></p></hdr>`,
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, data := range files {
		w, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = io.WriteString(w, data); e != nil {
			t.Fatal(e)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	doc, err := parseDOCX(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"FIRST HEADER", "SECOND HEADER", "SECOND HEADER"}
	if len(doc.Sections) != len(want) {
		t.Fatalf("sections %d", len(doc.Sections))
	}
	for i, wantText := range want {
		if len(doc.Sections[i].Header) != 1 || doc.Sections[i].Header[0].Runs[0].Text != wantText {
			t.Fatalf("section %d header: %+v", i, doc.Sections[i].Header)
		}
	}
	pdf, err := renderDOCX(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	text := pdfTextStreams(t, pdf)
	for _, word := range []string{"FIRST", "SECOND"} {
		var utf16 []byte
		for _, r := range word {
			utf16 = append(utf16, 0, byte(r))
		}
		if !bytes.Contains(text, utf16) {
			t.Fatalf("%s missing from PDF headers", word)
		}
	}
}

func TestUnsupportedCharactersInLaterSectionHeaderReturnError(t *testing.T) {
	doc := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440,
		Sections: []docSection{{}, {Header: []docParagraph{{Runs: []docRun{{Text: "𠀀"}}}}}},
		Blocks:   []docBlock{{Paragraph: &docParagraph{Runs: []docRun{{Text: "First"}}}, EndsSection: true}, {Paragraph: &docParagraph{Runs: []docRun{{Text: "Second"}}}}}}
	defer func() {
		if v := recover(); v != nil {
			t.Fatalf("converter panicked: %v", v)
		}
	}()
	if _, err := renderDOCX(context.Background(), doc); err == nil {
		t.Fatal("expected unsupported Unicode error")
	}
}

func TestComplexPageFieldsAreRecognized(t *testing.T) {
	node, err := parseXML(strings.NewReader(`<p><r><t>Page </t></r><r><fldChar fldCharType="begin"/></r><r><instrText> PAGE </instrText></r><r><fldChar fldCharType="separate"/></r><r><t>1</t></r><r><fldChar fldCharType="end"/></r><r><t> / </t></r><r><fldChar fldCharType="begin"/></r><r><instrText> NUMPAGES </instrText></r><r><fldChar fldCharType="separate"/></r><r><t>99</t></r><r><fldChar fldCharType="end"/></r></p>`))
	if err != nil {
		t.Fatal(err)
	}
	p := parseParagraph(node, 0, nil)
	page, total := false, false
	for _, run := range p.Runs {
		page = page || run.PageNumber
		total = total || run.TotalPages
	}
	if !page || !total {
		t.Fatalf("page field=%v total field=%v runs=%+v", page, total, p.Runs)
	}
}

func TestComplexPageFieldsWithoutCachedResults(t *testing.T) {
	node, err := parseXML(strings.NewReader(`<p><r><fldChar fldCharType="begin"/></r><r><instrText> PAGE </instrText></r><r><fldChar fldCharType="separate"/></r><r><rPr><b/><sz val="28"/></rPr><fldChar fldCharType="end"/></r><r><fldChar fldCharType="begin"/></r><r><instrText> NUMPAGES </instrText></r><r><fldChar fldCharType="separate"/></r><r><fldChar fldCharType="end"/></r></p>`))
	if err != nil {
		t.Fatal(err)
	}
	p := parseParagraph(node, 0, nil)
	if len(p.Runs) != 2 || !p.Runs[0].PageNumber || !p.Runs[0].Bold || p.Runs[0].Size != 28 || !p.Runs[1].TotalPages {
		t.Fatalf("fields and formatting missing: %+v", p.Runs)
	}
}

func TestRunHighlightStrikeAndVerticalPosition(t *testing.T) {
	node, err := parseXML(strings.NewReader(`<p><r><rPr><highlight val="yellow"/><strike/><vertAlign val="superscript"/></rPr><t>2</t></r><r><rPr><strike val="0"/><highlight val="none"/><vertAlign val="subscript"/></rPr><t>3</t></r></p>`))
	if err != nil {
		t.Fatal(err)
	}
	p := parseParagraph(node, 0, nil)
	if len(p.Runs) != 2 {
		t.Fatal(p.Runs)
	}
	if p.Runs[0].Highlight != "yellow" || !p.Runs[0].Strike || p.Runs[0].Vertical != "superscript" || p.Runs[1].Strike || p.Runs[1].Vertical != "subscript" {
		t.Fatalf("run formatting: %+v", p.Runs)
	}
}

func TestParagraphBottomBorderProperties(t *testing.T) {
	node, err := parseXML(strings.NewReader(`<p><pPr><pBdr><bottom val="single" sz="6" space="4" color="2E75B6"/></pBdr></pPr><r><t>Header</t></r></p>`))
	if err != nil {
		t.Fatal(err)
	}
	p := parseParagraph(node, 0, nil)
	if !p.BottomBorder.Enabled || p.BottomBorder.Size != 6 || p.BottomBorder.Space != 4 || p.BottomBorder.Color != "2E75B6" {
		t.Fatalf("paragraph border: %+v", p.BottomBorder)
	}
}

func TestAnchoredPicturePreservesPosition(t *testing.T) {
	node, err := parseXML(strings.NewReader(`<p><r><t>Text</t><drawing><anchor behindDoc="1"><positionH relativeFrom="page"><posOffset>1270000</posOffset></positionH><positionV relativeFrom="margin"><posOffset>254000</posOffset></positionV><extent cx="635000" cy="317500"/><wrapNone/><graphic><blip embed="rId1"/></graphic></anchor></drawing></r></p>`))
	if err != nil {
		t.Fatal(err)
	}
	p := parseParagraph(node, 0, nil)
	if len(p.Runs) != 2 || p.Runs[1].Anchor == nil {
		t.Fatalf("anchor missing: %+v", p.Runs)
	}
	a := p.Runs[1].Anchor
	if a.OffsetX != 100 || a.OffsetY != 20 || a.RelativeH != "page" || a.RelativeV != "margin" || !a.Behind || a.Wrap != "none" {
		t.Fatalf("anchor properties: %+v", a)
	}
}

func TestNestedTablePreservesCellContentOrder(t *testing.T) {
	var input bytes.Buffer
	z := zip.NewWriter(&input)
	w, err := z.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.WriteString(w, `<document><body><tbl><tblGrid><gridCol w="6000"/></tblGrid><tr><tc><p><r><t>Before</t></r></p><tbl><tblGrid><gridCol w="4000"/></tblGrid><tr><tc><p><r><t>Nested</t></r></p></tc></tr></tbl><p><r><t>After</t></r></p></tc></tr></tbl></body></document>`)
	if err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	doc, err := parseDOCX(input.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	cell := doc.Blocks[0].Table.Rows[0].Cells[0]
	if len(cell.Blocks) != 3 || cell.Blocks[0].Paragraph == nil || cell.Blocks[1].Table == nil || cell.Blocks[2].Paragraph == nil {
		t.Fatalf("nested content order: %+v", cell.Blocks)
	}
	pdf, err := renderDOCX(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	text := pdfTextStreams(t, pdf)
	previous := -1
	for _, word := range []string{"Before", "Nested", "After"} {
		var utf16 []byte
		for _, r := range word {
			utf16 = append(utf16, 0, byte(r))
		}
		if bytes.Count(text, utf16) != 1 {
			t.Fatalf("expected %s exactly once in PDF", word)
		}
		position := bytes.Index(text, utf16)
		if position <= previous {
			t.Fatalf("nested content out of order: %s", word)
		}
		previous = position
	}
}

func TestNestedTableResolvesImagesAndNumbering(t *testing.T) {
	files := map[string]string{
		"word/document.xml":            `<document><body><tbl><tblGrid><gridCol w="6000"/></tblGrid><tr><tc><tbl><tblGrid><gridCol w="4000"/></tblGrid><tr><tc><p><pPr><numPr><numId val="7"/><ilvl val="0"/></numPr></pPr><r><drawing><inline><extent cx="914400" cy="457200"/><blip embed="logo"/></inline></drawing><t>Item</t></r></p></tc></tr></tbl></tc></tr></tbl></body></document>`,
		"word/_rels/document.xml.rels": `<Relationships><Relationship Id="logo" Target="media/logo.png"/></Relationships>`,
		"word/media/logo.png":          "image bytes",
		"word/numbering.xml":           `<numbering><abstractNum abstractNumId="1"><lvl ilvl="0"><numFmt val="decimal"/><lvlText val="%1."/></lvl></abstractNum><num numId="7"><abstractNumId val="1"/></num></numbering>`,
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, data := range files {
		w, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = io.WriteString(w, data); e != nil {
			t.Fatal(e)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	d, err := parseDOCX(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	nested := d.Blocks[0].Table.Rows[0].Cells[0].Blocks[0].Table
	p := &nested.Rows[0].Cells[0].Paragraphs[0]
	if p.NumberLabel != "1." || len(p.Runs) != 2 || p.Runs[0].ImageType != "PNG" || string(p.Runs[0].ImageData) != "image bytes" {
		t.Fatalf("nested numbering/image not resolved: %+v", p)
	}
}

func TestAlternateContentDrawingPreservesImageOrder(t *testing.T) {
	node, err := parseXML(strings.NewReader(`<p><r><t>Before</t><AlternateContent><Choice><drawing><inline><extent cx="914400" cy="457200"/><graphic><blip embed="rId1"/></graphic></inline></drawing></Choice><Fallback><pict><shape><imagedata id="rId1"/></shape></pict></Fallback></AlternateContent><t>After</t></r></p>`))
	if err != nil {
		t.Fatal(err)
	}
	p := parseParagraph(node, 0, nil)
	if len(p.Runs) != 3 || p.Runs[0].Text != "Before" || p.Runs[1].ImageID != "rId1" || p.Runs[1].ImageWidth != 72 || p.Runs[2].Text != "After" {
		t.Fatalf("image or surrounding text missing/out of order: %+v", p.Runs)
	}
}

func TestVMLImagePreservesOrderAndDimensions(t *testing.T) {
	node, err := parseXML(strings.NewReader(`<p><r><t>Before</t><pict><shape style="width:1in;height:36pt"><imagedata id="image1"/></shape></pict><t>After</t></r></p>`))
	if err != nil {
		t.Fatal(err)
	}
	p := parseParagraph(node, 0, nil)
	if len(p.Runs) != 3 || p.Runs[0].Text != "Before" || p.Runs[1].ImageID != "image1" || p.Runs[1].ImageWidth != 72 || p.Runs[1].ImageHeight != 36 || p.Runs[2].Text != "After" {
		t.Fatalf("image missing, mis-sized or out of order: %+v", p.Runs)
	}
}

func TestVMLImageCropFractions(t *testing.T) {
	node, err := parseXML(strings.NewReader(`<p><r><pict><shape style="width:50pt;height:25pt"><imagedata id="logo" cropleft=".25" croptop="10%" cropright="16384f" cropbottom="-0.05"/></shape></pict></r></p>`))
	if err != nil {
		t.Fatal(err)
	}
	p := parseParagraph(node, 0, nil)
	if len(p.Runs) != 1 || p.Runs[0].ImageCrop != [4]int{25000, 10000, 25000, -5000} {
		t.Fatalf("incorrect VML crop: %+v", p.Runs)
	}
}

func TestVMLImagePageRelativeAnchor(t *testing.T) {
	node, err := parseXML(strings.NewReader(`<p><r><pict><shape style="position:absolute;margin-left:100pt;margin-top:80pt;width:50pt;height:25pt;mso-position-horizontal-relative:page;mso-position-vertical-relative:page;z-index:-1"><imagedata id="logo"/></shape></pict></r></p>`))
	if err != nil {
		t.Fatal(err)
	}
	p := parseParagraph(node, 0, nil)
	if len(p.Runs) != 1 || p.Runs[0].Anchor == nil {
		t.Fatalf("missing image anchor: %+v", p.Runs)
	}
	a := p.Runs[0].Anchor
	if a.RelativeH != "page" || a.RelativeV != "page" || a.OffsetX != 100 || a.OffsetY != 80 || !a.Behind {
		t.Fatalf("incorrect anchor: %+v", a)
	}
}

func TestDrawingAndVMLImageFlipFlags(t *testing.T) {
	for _, tc := range []struct {
		xml  string
		want [2]bool
	}{
		{`<p><r><drawing><inline><extent cx="635000" cy="317500"/><blip embed="i"/><spPr><xfrm flipH="0" flipV="true"/></spPr></inline></drawing></r></p>`, [2]bool{false, true}},
		{`<p><r><pict><shape style="width:50pt;height:25pt;flip:x y"><imagedata id="i"/></shape></pict></r></p>`, [2]bool{true, true}},
	} {
		node, err := parseXML(strings.NewReader(tc.xml))
		if err != nil {
			t.Fatal(err)
		}
		p := parseParagraph(node, 0, nil)
		if len(p.Runs) != 1 || p.Runs[0].ImageFlip != tc.want {
			t.Errorf("flip=%+v, want %+v", p.Runs, tc.want)
		}
	}
}

func TestSectionPageNumberProperties(t *testing.T) {
	node, err := parseXML(strings.NewReader(`<sectPr><pgNumType start="4" fmt="upperRoman"/></sectPr>`))
	if err != nil {
		t.Fatal(err)
	}
	sec := readSection(node, docSection{}, nil, nil, nil, 0, nil)
	if !sec.HasPageStart || sec.PageStart != 4 || sec.PageFormat != "upperRoman" {
		t.Fatalf("page number settings missing: %+v", sec)
	}
	next := readSection(nil, sec, nil, nil, nil, 0, nil)
	if next.HasPageStart || next.PageFormat != "decimal" {
		t.Fatalf("page restart or format leaked into next section: %+v", next)
	}
}

func TestPageFieldFormatSwitches(t *testing.T) {
	for _, tc := range []struct{ instruction, want string }{
		{`PAGE \* ROMAN`, "upperRoman"}, {`PAGE \* roman`, "lowerRoman"},
		{`PAGE \* ALPHABETIC`, "upperLetter"}, {`PAGE \* alphabetic`, "lowerLetter"},
		{`PAGE \* Arabic`, "decimal"}, {`PAGE \* MERGEFORMAT`, ""},
	} {
		if got := fieldNumberFormat(tc.instruction); got != tc.want {
			t.Errorf("%q: got %q, want %q", tc.instruction, got, tc.want)
		}
	}
}

func TestVMLImageDefaultAndDisabledBorders(t *testing.T) {
	for _, tc := range []struct {
		attrs      string
		wantBorder bool
	}{{"", true}, {`stroked="false"`, false}, {`stroked="f"`, false}} {
		node, err := parseXML(strings.NewReader(`<p><r><pict><shape style="width:50pt;height:25pt" ` + tc.attrs + `><imagedata id="logo"/></shape></pict></r></p>`))
		if err != nil {
			t.Fatal(err)
		}
		p := parseParagraph(node, 0, nil)
		if len(p.Runs) != 1 || (p.Runs[0].ImageStroke != nil) != tc.wantBorder {
			t.Fatalf("attrs=%q runs=%+v", tc.attrs, p.Runs)
		}
		if tc.wantBorder && p.Runs[0].ImageStroke.Width != 0.75 {
			t.Fatalf("default width=%v", p.Runs[0].ImageStroke.Width)
		}
	}
}

func TestVerticalMergeIsParsed(t *testing.T) {
	node, err := parseXML(strings.NewReader(`<tbl><tblGrid><gridCol w="2000"/></tblGrid><tr><tc><tcPr><vMerge val="restart"/></tcPr><p><r><t>Merged</t></r></p></tc></tr><tr><tc><tcPr><vMerge/></tcPr><p/></tc></tr></tbl>`))
	if err != nil {
		t.Fatal(err)
	}
	table := parseTable(node, 0, nil)
	if table.Rows[0].Cells[0].VMerge != "restart" || table.Rows[1].Cells[0].VMerge != "continue" {
		t.Fatalf("merge states: %+v", table.Rows)
	}
}

func TestParagraphInheritsStyleAlignmentAndIndent(t *testing.T) {
	parse := func(s string) *xmlNode {
		node, err := parseXML(strings.NewReader(s))
		if err != nil {
			t.Fatal(err)
		}
		return node
	}
	styles := map[string]paragraphStyle{
		"base":  {paragraph: parse(`<pPr><jc val="right"/><ind left="720" right="360" firstLine="120"/><spacing before="120" after="240"/></pPr>`)},
		"child": {basedOn: "base", paragraph: parse(`<pPr><ind left="1080"/><spacing after="60"/></pPr>`)},
	}
	p := parseParagraph(parse(`<p><pPr><pStyle val="child"/><ind right="0"/></pPr><r><t>Example</t></r></p>`), 0, styles)
	if p.Align != "right" || p.Left != 1080 || p.Right != 0 || p.FirstLine != 120 || p.Before != 120 || p.After != 60 {
		t.Fatalf("inherited paragraph properties: %+v", p)
	}
}

func TestTableCellShadingIsParsed(t *testing.T) {
	node, err := parseXML(strings.NewReader(`<tbl><tblGrid><gridCol w="2000"/></tblGrid><tr><tc><tcPr><shd val="clear" fill="D6EAF8"/></tcPr><p><r><t>Header</t></r></p></tc></tr></tbl>`))
	if err != nil {
		t.Fatal(err)
	}
	table := parseTable(node, 0, nil)
	if got := table.Rows[0].Cells[0].Fill; got != "D6EAF8" {
		t.Fatalf("cell fill = %q", got)
	}
}

func TestTableRowHeightProperties(t *testing.T) {
	node, err := parseXML(strings.NewReader(`<tbl><tblGrid><gridCol w="2000"/></tblGrid><tr><trPr><trHeight val="800" hRule="atLeast"/></trPr><tc><p><r><t>Minimum</t></r></p></tc></tr><tr><trPr><trHeight val="500" hRule="exact"/></trPr><tc><p><r><t>Exact</t></r></p></tc></tr></tbl>`))
	if err != nil {
		t.Fatal(err)
	}
	t1 := parseTable(node, 0, nil)
	if t1.Rows[0].Height != 800 || t1.Rows[0].HeightRule != "atLeast" || t1.Rows[1].Height != 500 || t1.Rows[1].HeightRule != "exact" {
		t.Fatalf("row heights: %+v", t1.Rows)
	}
}

func TestParagraphKeepLinesAndKeepNextAreInherited(t *testing.T) {
	node, err := parseXML(strings.NewReader(`<p><pPr><pStyle val="heading"/><keepNext val="0"/></pPr><r><t>Heading</t></r></p>`))
	if err != nil {
		t.Fatal(err)
	}
	style, err := parseXML(strings.NewReader(`<pPr><keepLines/><keepNext/></pPr>`))
	if err != nil {
		t.Fatal(err)
	}
	p := parseParagraph(node, 0, map[string]paragraphStyle{"heading": {paragraph: style}})
	if !p.KeepLines || p.KeepNext {
		t.Fatalf("keep properties: %+v", p)
	}
}

func TestParagraphLineSpacingRuleInheritance(t *testing.T) {
	parse := func(s string) *xmlNode {
		n, err := parseXML(strings.NewReader(s))
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	styles := map[string]paragraphStyle{"base": {paragraph: parse(`<pPr><spacing line="360" lineRule="auto"/></pPr>`)}}
	p := parseParagraph(parse(`<p><pPr><pStyle val="base"/></pPr><r><t>Text</t></r></p>`), 0, styles)
	if p.Line != 360 || p.LineRule != "auto" {
		t.Fatalf("line spacing: %+v", p)
	}
}

func TestDocumentDefaultParagraphSpacingIsApplied(t *testing.T) {
	files := map[string]string{
		"word/document.xml": `<document><body><p><r><t>Default</t></r></p><p><pPr><spacing line="240" lineRule="auto"/></pPr><r><t>Override</t></r></p></body></document>`,
		"word/styles.xml":   `<styles><docDefaults><pPrDefault><pPr><spacing line="360" lineRule="auto" after="200"/></pPr></pPrDefault></docDefaults></styles>`,
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, data := range files {
		w, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = io.WriteString(w, data); e != nil {
			t.Fatal(e)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	d, err := parseDOCX(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if d.Blocks[0].Paragraph.Line != 360 || d.Blocks[1].Paragraph.Line != 240 {
		t.Fatalf("default spacing not inherited: %+v %+v", d.Blocks[0].Paragraph, d.Blocks[1].Paragraph)
	}
}

func TestTableStyleSpacingOverridesDocumentDefault(t *testing.T) {
	files := map[string]string{
		"word/document.xml": `<document><body><tbl><tblPr><tblStyle val="Grid"/></tblPr><tblGrid><gridCol w="2000"/></tblGrid><tr><tc><p><r><t>Styled</t></r></p><p><pPr><spacing line="480" lineRule="auto"/></pPr><r><t>Override</t></r></p></tc></tr></tbl></body></document>`,
		"word/styles.xml":   `<styles><docDefaults><pPrDefault><pPr><spacing line="360" lineRule="auto"/></pPr></pPrDefault></docDefaults><style type="table" styleId="Grid"><pPr><spacing line="240" lineRule="auto"/></pPr></style></styles>`,
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, data := range files {
		w, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = io.WriteString(w, data); e != nil {
			t.Fatal(e)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	d, err := parseDOCX(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	ps := d.Blocks[0].Table.Rows[0].Cells[0].Paragraphs
	if len(ps) != 2 || ps[0].Line != 240 || ps[1].Line != 480 {
		t.Fatalf("style precedence: %+v", ps)
	}
}

func TestBookmarkAndInternalHyperlinkAreParsedInOrder(t *testing.T) {
	node, err := parseXML(strings.NewReader(`<p><hyperlink anchor="section2"><r><t>Go to section</t></r></hyperlink><bookmarkStart id="3" name="section2"/><r><t>Destination</t></r><bookmarkEnd id="3"/></p>`))
	if err != nil {
		t.Fatal(err)
	}
	p := parseParagraph(node, 0, nil)
	if len(p.Runs) != 3 || p.Runs[0].Link != "#section2" || p.Runs[1].Bookmark != "section2" || p.Runs[2].Text != "Destination" {
		t.Fatalf("internal links/bookmarks: %+v", p.Runs)
	}
}

func TestSplitSimplePageFieldAndOtherCachedFields(t *testing.T) {
	for _, tc := range []struct {
		instruction string
		wantRuns    int
		page, total bool
	}{
		{"PAGE", 1, true, false},
		{"NUMPAGES", 1, false, true},
		{"AUTHOR", 2, false, false},
	} {
		t.Run(tc.instruction, func(t *testing.T) {
			node, err := parseXML(strings.NewReader(`<p><fldSimple instr="` + tc.instruction + `"><r><t>1</t></r><r><t>2</t></r></fldSimple></p>`))
			if err != nil {
				t.Fatal(err)
			}
			p := parseParagraph(node, 0, nil)
			if len(p.Runs) != tc.wantRuns {
				t.Fatalf("got %d runs, want %d", len(p.Runs), tc.wantRuns)
			}
			if p.Runs[0].PageNumber != tc.page || p.Runs[0].TotalPages != tc.total {
				t.Fatalf("unexpected field flags: %+v", p.Runs[0])
			}
		})
	}
}

func TestSimplePageFieldsWithoutCachedResults(t *testing.T) {
	node, err := parseXML(strings.NewReader(`<p><fldSimple instr=" PAGE \* ROMAN "><r><rPr><b/><sz val="28"/></rPr><t></t></r></fldSimple><fldSimple instr=" NUMPAGES "><r/></fldSimple><fldSimple instr=" AUTHOR "><r/></fldSimple></p>`))
	if err != nil {
		t.Fatal(err)
	}
	p := parseParagraph(node, 0, nil)
	if len(p.Runs) != 2 {
		t.Fatalf("got %d runs, want two page fields", len(p.Runs))
	}
	if !p.Runs[0].PageNumber || !p.Runs[0].Bold || p.Runs[0].Size != 28 || p.Runs[0].FieldFormat != "upperRoman" {
		t.Fatalf("unexpected page field: %+v", p.Runs[0])
	}
	if !p.Runs[1].TotalPages {
		t.Fatalf("missing total pages: %+v", p.Runs[1])
	}
}
