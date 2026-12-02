package main

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"context"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestConvertAgreementProducesPDF(t *testing.T) {
	data, err := os.ReadFile("examples/mau-bien-ban-thoa-thuan.docx")
	if err != nil {
		t.Fatal(err)
	}
	pdf, err := (goEngine{}).Convert(context.Background(), "agreement.docx", data, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatal("conversion did not produce a PDF")
	}
}

func TestConvertDOCXWithInlineImage(t *testing.T) {
	var input bytes.Buffer
	zw := zip.NewWriter(&input)
	files := map[string][]byte{
		"word/document.xml":            []byte(`<w:document xmlns:w="urn:w" xmlns:r="urn:r" xmlns:wp="urn:wp" xmlns:a="urn:a"><w:body><w:p><w:r><w:drawing><wp:inline><wp:extent cx="914400" cy="457200"/><a:graphic><a:blip r:embed="rId1"/></a:graphic></wp:inline></w:drawing></w:r></w:p></w:body></w:document>`),
		"word/_rels/document.xml.rels": []byte(`<Relationships><Relationship Id="rId1" Target="media/image1.png"/></Relationships>`),
		"word/media/image1.png":        {137, 80, 78, 71, 13, 10, 26, 10, 0, 0, 0, 13, 73, 72, 68, 82, 0, 0, 0, 1, 0, 0, 0, 1, 8, 2, 0, 0, 0, 144, 119, 83, 222, 0, 0, 0, 12, 73, 68, 65, 84, 8, 215, 99, 248, 207, 192, 0, 0, 3, 1, 1, 0, 24, 221, 141, 176, 0, 0, 0, 0, 73, 69, 78, 68, 174, 66, 96, 130},
	}
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	pdf, err := (goEngine{}).Convert(context.Background(), "image.docx", input.Bytes(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(pdf, []byte("/Subtype /Image")) {
		t.Fatal("PDF has no image object")
	}
}

func TestUnsupportedSupplementaryUnicodeReturnsError(t *testing.T) {
	var input bytes.Buffer
	zw := zip.NewWriter(&input)
	w, err := zw.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.WriteString(w, `<document><body><p><r><t>Launch 𠀀</t></r></p></body></document>`)
	if err != nil {
		t.Fatal(err)
	}
	if err = zw.Close(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if v := recover(); v != nil {
			t.Fatalf("converter panicked: %v", v)
		}
	}()
	if _, err = (goEngine{}).Convert(context.Background(), "emoji.docx", input.Bytes(), nil); err == nil {
		t.Fatal("expected a clear error for unsupported Unicode")
	}
}

func TestJustificationFillsOnlyWrappedLines(t *testing.T) {
	line := textLine{width: 50, parts: []fragment{{text: "one", width: 20}, {text: " ", width: 5}, {text: "two", width: 25}}}
	if got := justificationExtra(line, 90, true); got != 40 {
		t.Fatalf("extra spacing = %v", got)
	}
	if got := justificationExtra(line, 90, false); got != 0 {
		t.Fatalf("last line should not be justified: %v", got)
	}
}

func TestExplicitPageBreakStartsNewPage(t *testing.T) {
	var input bytes.Buffer
	z := zip.NewWriter(&input)
	w, err := z.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.WriteString(w, `<document><body><p><r><t>Page one</t><br type="page"/><t>Page two</t></r></p></body></document>`)
	if err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	pdf, err := (goEngine{}).Convert(context.Background(), "break.docx", input.Bytes(), nil)
	if err != nil {
		t.Fatal(err)
	}
	pages := regexp.MustCompile(`/Type\s*/Page\b`).FindAll(pdf, -1)
	if len(pages) != 2 {
		t.Fatalf("expected 2 pages, got %d", len(pages))
	}
}

func TestPageBreakBeforeParagraph(t *testing.T) {
	var input bytes.Buffer
	z := zip.NewWriter(&input)
	w, err := z.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.WriteString(w, `<document><body><p><r><t>First page</t></r></p><p><pPr><pageBreakBefore/></pPr><r><t>Second page</t></r></p></body></document>`)
	if err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	pdf, err := (goEngine{}).Convert(context.Background(), "break.docx", input.Bytes(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(regexp.MustCompile(`/Type\s*/Page\b`).FindAll(pdf, -1)); got != 2 {
		t.Fatalf("expected 2 pages, got %d", got)
	}
}

func TestLongTableRowSpansPages(t *testing.T) {
	cell := docCell{Span: 1, Width: 8000}
	for i := 0; i < 180; i++ {
		cell.Paragraphs = append(cell.Paragraphs, docParagraph{Runs: []docRun{{Text: fmt.Sprintf("Line %03d", i), Size: 24}}})
	}
	table := docTable{Grid: []int{8000}, Borders: true, Rows: []docRow{{Cells: []docCell{cell}}}}
	doc := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1000, MarginRight: 1000, MarginTop: 1000, MarginBottom: 1000, Blocks: []docBlock{{Table: &table}}}
	pdf, err := renderDOCX(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	if pages := len(regexp.MustCompile(`/Type\s*/Page\b`).FindAll(pdf, -1)); pages < 3 {
		t.Fatalf("expected long row to span at least 3 pages, got %d", pages)
	}
	text := pdfTextStreams(t, pdf)
	word := []byte{0, 'L', 0, 'i', 0, 'n', 0, 'e'}
	if got := bytes.Count(text, word); got != 180 {
		t.Fatalf("expected each line once in PDF, got %d", got)
	}
	if !bytes.Contains(text, []byte{0, '1', 0, '7', 0, '9'}) {
		t.Fatal("last line is missing")
	}

}

func TestRunningHeaderPageAndTotalFields(t *testing.T) {
	header := docParagraph{Runs: []docRun{{Text: "Page "}, {Text: "1", PageNumber: true}, {Text: " of "}, {Text: "99", TotalPages: true}}}
	doc := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440, HeaderDistance: 720, Header: []docParagraph{header}, Blocks: []docBlock{
		{Paragraph: &docParagraph{Runs: []docRun{{Text: "Alpha"}}}},
		{Paragraph: &docParagraph{PageBreakBefore: true, Runs: []docRun{{Text: "Beta"}}}},
	}}
	pdf, err := renderDOCX(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	text := pdfTextStreams(t, pdf)
	if bytes.Count(text, []byte{0, '2'}) < 3 {
		t.Fatalf("second page and total page fields were not updated")
	}
	if bytes.Contains(text, []byte{0, '{', 0, 'n', 0, 'b', 0, '}'}) {
		t.Fatal("page count alias was not replaced")
	}
}

func TestTabAdvancesToParagraphTabStop(t *testing.T) {
	doc := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440}
	r, err := newRenderer(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	p := docParagraph{Tabs: []int{1440}, Runs: []docRun{{Text: "A\tB", Size: 24}}}
	lines := r.lines(p, 400)
	if len(lines) != 1 || len(lines[0].parts) != 3 {
		t.Fatalf("unexpected tab layout: %+v", lines)
	}
	startB := lines[0].parts[0].width + lines[0].parts[1].width
	if math.Abs(startB-72) > 0.01 {
		t.Fatalf("B starts at %.2f pt, expected 72 pt", startB)
	}
}

func TestTabWidthIsRecomputedAfterLineWrap(t *testing.T) {
	doc := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440}
	r, err := newRenderer(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	p := docParagraph{Tabs: []int{400, 800}, Runs: []docRun{{Text: "1234567890\tX", Size: 24}}}
	lines := r.lines(p, 35)
	if len(lines) < 2 {
		t.Fatalf("expected wrapped lines: %+v", lines)
	}
	last := lines[len(lines)-1]
	if len(last.parts) < 1 || !last.parts[0].tab {
		t.Fatalf("expected tab on wrapped line: %+v", lines)
	}
	if math.Abs(last.parts[0].width-20) > 0.01 {
		t.Fatalf("tab after wrap: got %.2f, expected 20", last.parts[0].width)
	}
}

func TestEmojiIsRenderedAsEmbeddedImage(t *testing.T) {
	var input bytes.Buffer
	z := zip.NewWriter(&input)
	w, err := z.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.WriteString(w, `<document><body><p><r><t>Hello 😀 👨‍👩‍👧‍👦!</t></r></p></body></document>`)
	if err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	pdf, err := (goEngine{}).Convert(context.Background(), "emoji.docx", input.Bytes(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if count := bytes.Count(pdf, []byte("/Subtype /Image")); count != 2 {
		t.Fatalf("expected 2 emoji glyph images, got %d", count)
	}
	text := pdfTextStreams(t, pdf)
	if !bytes.Contains(text, []byte("/ActualText <FEFFD83DDE00>")) || !bytes.Contains(text, []byte("/ActualText <FEFFD83DDC68200D")) {
		t.Fatal("emoji ActualText missing from PDF")
	}
	if !bytes.Contains(text, []byte{0, 'H', 0, 'e', 0, 'l', 0, 'l', 0, 'o'}) {
		t.Fatal("text before emoji missing")
	}
}

func TestEmojiListMarkerDoesNotPanic(t *testing.T) {
	p := docParagraph{NumberLabel: "😀", Left: 720, FirstLine: -360, Runs: []docRun{{Text: "Item", Size: 24}}}
	doc := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440, Blocks: []docBlock{{Paragraph: &p}}}
	defer func() {
		if v := recover(); v != nil {
			t.Fatalf("emoji marker panicked: %v", v)
		}
	}()
	pdf, err := renderDOCX(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(pdf, []byte("/Subtype /Image")) {
		t.Fatal("emoji marker image missing")
	}
}

func TestHighlightAndStrikeAreDrawn(t *testing.T) {
	p := docParagraph{Runs: []docRun{{Text: "Highlighted", Size: 24, Highlight: "yellow", Strike: true}}}
	doc := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440, Blocks: []docBlock{{Paragraph: &p}}}
	pdf, err := renderDOCX(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	stream := pdfTextStreams(t, pdf)
	if !bytes.Contains(stream, []byte("1.000 1.000 0.000 rg")) || !bytes.Contains(stream, []byte(" l S")) {
		t.Fatalf("highlight or strike drawing missing")
	}
}

func TestVerticalRunLayoutUsesSmallerShiftedFont(t *testing.T) {
	doc := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440}
	r, err := newRenderer(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	p := docParagraph{Runs: []docRun{{Text: "x", Size: 24}, {Text: "2", Size: 24, Vertical: "superscript"}, {Text: "n", Size: 24, Vertical: "subscript"}}}
	line := r.lines(p, 200)[0]
	if len(line.parts) != 3 || line.parts[1].size >= line.parts[0].size || line.parts[1].baselineShift >= 0 || line.parts[2].baselineShift <= 0 {
		t.Fatalf("vertical layout: %+v", line.parts)
	}
}

func TestCapsAndSmallCapsPreserveOriginalText(t *testing.T) {
	doc := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440}
	r, err := newRenderer(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	p := docParagraph{Runs: []docRun{{Text: "Café", Size: 24, Caps: true}, {Text: "Small", Size: 24, SmallCaps: true}}}
	lines := r.lines(p, 200)
	if len(lines) != 1 || len(lines[0].parts) < 3 {
		t.Fatalf("case fragments: %+v", lines)
	}
	parts := lines[0].parts
	if parts[0].text != "CAFÉ" || parts[0].actualText != "Café" {
		t.Fatalf("caps fragment: %+v", parts[0])
	}
	if parts[1].text != "S" || parts[2].text != "MALL" || parts[2].size >= parts[1].size || parts[2].actualText != "mall" {
		t.Fatalf("small caps fragments: %+v", parts)
	}
	doc.Blocks = []docBlock{{Paragraph: &p}}
	pdf, err := renderDOCX(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	stream := pdfTextStreams(t, pdf)
	if !bytes.Contains(stream, []byte("/ActualText <FEFF00430061006600E9>")) {
		t.Fatal("original mixed-case text missing from ActualText")
	}

}

func TestFloatingImageDoesNotChangeTextFlow(t *testing.T) {
	png := []byte{137, 80, 78, 71, 13, 10, 26, 10, 0, 0, 0, 13, 73, 72, 68, 82, 0, 0, 0, 1, 0, 0, 0, 1, 8, 2, 0, 0, 0, 144, 119, 83, 222, 0, 0, 0, 12, 73, 68, 65, 84, 8, 215, 99, 248, 207, 192, 0, 0, 3, 1, 1, 0, 24, 221, 141, 176, 0, 0, 0, 0, 73, 69, 78, 68, 174, 66, 96, 130}
	p := docParagraph{Runs: []docRun{{Text: "A", Size: 24}, {ImageID: "logo", ImageData: png, ImageType: "PNG", ImageWidth: 50, ImageHeight: 25, Anchor: &imageAnchor{RelativeH: "page", RelativeV: "page", OffsetX: 100, OffsetY: 200, Wrap: "none"}}, {Text: "B", Size: 24}}}
	doc := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440, Blocks: []docBlock{{Paragraph: &p}}}
	r, err := newRenderer(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	lines := r.lines(p, 400)
	if len(lines) != 1 || len(lines[0].parts) != 2 {
		t.Fatalf("floating image affected text line: %+v", lines)
	}
	pdf, err := renderDOCX(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	stream := pdfTextStreams(t, pdf)
	if !bytes.Contains(stream, []byte("50.00000 0 0 25.00000 100.00000 616.90000 cm")) {
		t.Fatalf("image not placed at page position: %q", stream)
	}
	if bytes.Index(stream, []byte(" cm /I")) < bytes.Index(stream, []byte{0, 'B'}) {
		t.Fatal("foreground image should be drawn after paragraph text")
	}

}

func TestFloatingImagePositionAcrossMixedPageSizes(t *testing.T) {
	png := []byte{137, 80, 78, 71, 13, 10, 26, 10, 0, 0, 0, 13, 73, 72, 68, 82, 0, 0, 0, 1, 0, 0, 0, 1, 8, 2, 0, 0, 0, 144, 119, 83, 222, 0, 0, 0, 12, 73, 68, 65, 84, 8, 215, 99, 248, 207, 192, 0, 0, 3, 1, 1, 0, 24, 221, 141, 176, 0, 0, 0, 0, 73, 69, 78, 68, 174, 66, 96, 130}
	p := docParagraph{Runs: []docRun{{Text: "A", Size: 24}, {ImageID: "logo", ImageData: png, ImageType: "PNG", ImageWidth: 50, ImageHeight: 25, Anchor: &imageAnchor{RelativeH: "page", RelativeV: "page", OffsetX: 100, OffsetY: 200, Wrap: "none"}}}}
	s1 := docSection{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440}
	s2 := docSection{PageWidth: 16838, PageHeight: 11906, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440}
	doc := docDocument{PageWidth: s1.PageWidth, PageHeight: s1.PageHeight, MarginLeft: s1.MarginLeft, MarginRight: s1.MarginRight, MarginTop: s1.MarginTop, MarginBottom: s1.MarginBottom, Sections: []docSection{s1, s2}, Blocks: []docBlock{{Paragraph: &p, EndsSection: true}, {Paragraph: &docParagraph{Runs: []docRun{{Text: "Landscape"}}}}}}
	pdf, err := renderDOCX(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(pdfTextStreams(t, pdf), []byte("50.00000 0 0 25.00000 100.00000 616.90000 cm")) {
		t.Fatal("foreground image misplaced when last page has different height")
	}
}

func TestImageAndEmojiHyperlinks(t *testing.T) {
	var input bytes.Buffer
	z := zip.NewWriter(&input)
	files := map[string][]byte{
		"word/document.xml":            []byte(`<document xmlns:r="urn:r"><body><p><hyperlink r:id="outer"><r><drawing><inline><extent cx="635000" cy="317500"/><graphic><hlinkClick r:id="imageLink"/><blip r:embed="image"/></graphic></inline></drawing></r></hyperlink><hyperlink anchor="target"><r><t>😀</t></r></hyperlink></p><p><pPr><pageBreakBefore/></pPr><bookmarkStart id="1" name="target"/><r><t>Destination</t></r></p></body></document>`),
		"word/_rels/document.xml.rels": []byte(`<Relationships><Relationship Id="image" Target="media/image.png"/><Relationship Id="outer" Target="https://outer.example/"/><Relationship Id="imageLink" Target="https://image.example/"/></Relationships>`),
		"word/media/image.png":         {137, 80, 78, 71, 13, 10, 26, 10, 0, 0, 0, 13, 73, 72, 68, 82, 0, 0, 0, 1, 0, 0, 0, 1, 8, 2, 0, 0, 0, 144, 119, 83, 222, 0, 0, 0, 12, 73, 68, 65, 84, 8, 215, 99, 248, 207, 192, 0, 0, 3, 1, 1, 0, 24, 221, 141, 176, 0, 0, 0, 0, 73, 69, 78, 68, 174, 66, 96, 130},
	}
	for name, content := range files {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	pdf, err := (goEngine{}).Convert(context.Background(), "links.docx", input.Bytes(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := bytes.Count(pdf, []byte("/Subtype /Link")); n != 2 {
		t.Fatalf("expected two link annotations, got %d", n)
	}
	if !bytes.Contains(pdf, []byte("/URI (https://image.example/)")) || bytes.Contains(pdf, []byte("/URI (https://outer.example/)")) {
		t.Fatal("image hyperlink relationship was not applied")
	}
	if !bytes.Contains(pdf, []byte("/Dest [5 0 R /XYZ")) {
		t.Fatal("emoji hyperlink must target the bookmark on page two")
	}
}

func TestFloatingImageHyperlinkRemainsOnOriginalPage(t *testing.T) {
	png := []byte{137, 80, 78, 71, 13, 10, 26, 10, 0, 0, 0, 13, 73, 72, 68, 82, 0, 0, 0, 1, 0, 0, 0, 1, 8, 2, 0, 0, 0, 144, 119, 83, 222, 0, 0, 0, 12, 73, 68, 65, 84, 8, 215, 99, 248, 207, 192, 0, 0, 3, 1, 1, 0, 24, 221, 141, 176, 0, 0, 0, 0, 73, 69, 78, 68, 174, 66, 96, 130}
	p := docParagraph{Runs: []docRun{{Text: "A"}, {ImageID: "logo", ImageData: png, ImageType: "PNG", ImageWidth: 50, ImageHeight: 25, Link: "https://image.example/", Anchor: &imageAnchor{RelativeH: "page", RelativeV: "page", OffsetX: 100, OffsetY: 200, Wrap: "none"}}}}
	s1 := docSection{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440}
	s2 := docSection{PageWidth: 16838, PageHeight: 11906, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440}
	d := docDocument{PageWidth: s1.PageWidth, PageHeight: s1.PageHeight, MarginLeft: s1.MarginLeft, MarginRight: s1.MarginRight, MarginTop: s1.MarginTop, MarginBottom: s1.MarginBottom, Sections: []docSection{s1, s2}, Blocks: []docBlock{{Paragraph: &p, EndsSection: true}, {Paragraph: &docParagraph{Runs: []docRun{{Text: "Page two"}}}}}}
	pdf, err := renderDOCX(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(pdf, []byte("/Rect [100.00 641.90 150.00 616.90]")) || !bytes.Contains(pdf, []byte("/URI (https://image.example/)")) {
		t.Fatal("floating image link has incorrect position or target")
	}
}

func TestLongNestedTableFlowsAcrossPagesWithoutDuplicates(t *testing.T) {
	inner := docCell{Span: 1, Width: 5000}
	for i := 0; i < 180; i++ {
		inner.Paragraphs = append(inner.Paragraphs, docParagraph{Runs: []docRun{{Text: fmt.Sprintf("Nested %03d", i), Size: 24}}})
	}
	nested := docTable{Grid: []int{5000}, Borders: true, Rows: []docRow{{Cells: []docCell{inner}}}}
	before := docParagraph{Runs: []docRun{{Text: "BeforeNested"}}}
	after := docParagraph{Runs: []docRun{{Text: "AfterNested"}}}
	outer := docCell{Span: 1, Width: 7000, Blocks: []docBlock{{Paragraph: &before}, {Table: &nested}, {Paragraph: &after}}}
	table := docTable{Grid: []int{7000}, Borders: true, Rows: []docRow{{Cells: []docCell{outer}}}}
	doc := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1000, MarginRight: 1000, MarginTop: 1000, MarginBottom: 1000, Blocks: []docBlock{{Table: &table}}}
	pdf, err := renderDOCX(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	if pages := len(regexp.MustCompile(`/Type\s*/Page\b`).FindAll(pdf, -1)); pages < 3 {
		t.Fatalf("expected at least 3 pages, got %d", pages)
	}
	text := pdfTextStreams(t, pdf)
	word := []byte{'(', 0, 'N', 0, 'e', 0, 's', 0, 't', 0, 'e', 0, 'd', ')'}
	if got := bytes.Count(text, word); got != 180 {
		t.Fatalf("expected 180 nested lines, got %d", got)
	}
	for _, label := range []string{"BeforeNested", "AfterNested"} {
		var value []byte
		for _, c := range label {
			value = append(value, 0, byte(c))
		}
		if bytes.Count(text, value) != 1 {
			t.Fatalf("missing or duplicated %s", label)
		}
	}
}

func TestVerticalMergeRemovesInteriorBorder(t *testing.T) {
	cell := func(text string) docCell {
		return docCell{Span: 1, Width: 2000, Paragraphs: []docParagraph{{Runs: []docRun{{Text: text, Size: 24}}}}}
	}
	merged := cell("Merged")
	merged.VMerge = "restart"
	continued := cell("")
	continued.VMerge = "continue"
	table := docTable{Grid: []int{2000, 2000}, Borders: true, Rows: []docRow{{Cells: []docCell{merged, cell("One")}}, {Cells: []docCell{continued, cell("Two")}}}}
	doc := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440, Blocks: []docBlock{{Table: &table}}}
	pdf, err := renderDOCX(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	stream := pdfTextStreams(t, pdf)
	if bytes.Contains(stream, []byte("\n66.60 769.90 100.00 -13.80 re S")) {
		t.Fatalf("merged cell still has an interior border: %q", stream)
	}
	if bytes.Count(stream, []byte{0, 'M', 0, 'e', 0, 'r', 0, 'g', 0, 'e', 0, 'd'}) != 1 {
		t.Fatal("merged cell text missing or duplicated")
	}
}

func TestLongUnbrokenWordWrapsWithinPage(t *testing.T) {
	doc := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440}
	r, err := newRenderer(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	content := strings.Repeat("abcdef", 40)
	p := docParagraph{Runs: []docRun{{Text: content, Size: 24}}}
	lines := r.lines(p, 70)
	if len(lines) < 2 {
		t.Fatalf("long word did not wrap: %+v", lines)
	}
	var got strings.Builder
	for _, line := range lines {
		if line.width > 70.01 {
			t.Fatalf("line exceeds width: %.2f", line.width)
		}
		for _, part := range line.parts {
			got.WriteString(part.text)
		}
	}
	if got.String() != content {
		t.Fatalf("content changed: %q", got.String())
	}
}

func TestLongCapsWrapPreservesOriginalText(t *testing.T) {
	d := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440}
	r, err := newRenderer(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	original := strings.Repeat("a\u0301bc", 30)
	p := docParagraph{Runs: []docRun{{Text: original, Size: 24, Caps: true}}}
	lines := r.lines(p, 75)
	var restored strings.Builder
	for _, line := range lines {
		if line.width > 75.01 {
			t.Fatalf("line overflow: %v", line.width)
		}
		for _, part := range line.parts {
			if part.actualText != "" {
				restored.WriteString(part.actualText)
			} else {
				restored.WriteString(part.text)
			}
		}
	}
	if restored.String() != original {
		t.Fatalf("original text changed: %q", restored.String())
	}
}

func TestVerticalMergeCenteredContentAcrossPageBreak(t *testing.T) {
	paragraphs := func(prefix string, n int) []docParagraph {
		var out []docParagraph
		for i := 0; i < n; i++ {
			out = append(out, docParagraph{Runs: []docRun{{Text: fmt.Sprintf("%s%02d", prefix, i), Size: 24}}})
		}
		return out
	}
	merged := docCell{Span: 1, Width: 3000, VMerge: "restart", VerticalAlign: "center", Paragraphs: paragraphs("Merge", 6)}
	next := docCell{Span: 1, Width: 3000, VMerge: "continue"}
	table := docTable{Grid: []int{3000, 3000}, Borders: true, Rows: []docRow{
		{Cells: []docCell{merged, {Span: 1, Width: 3000, Paragraphs: paragraphs("Left", 8)}}},
		{Cells: []docCell{next, {Span: 1, Width: 3000, Paragraphs: paragraphs("Right", 8)}}},
	}}
	doc := docDocument{PageWidth: 6000, PageHeight: 5000, MarginLeft: 500, MarginRight: 500, MarginTop: 500, MarginBottom: 500, Blocks: []docBlock{{Table: &table}}}
	pdf, err := renderDOCX(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	if pages := len(regexp.MustCompile(`/Type\s*/Page\b`).FindAll(pdf, -1)); pages < 2 {
		t.Fatalf("expected multiple pages, got %d", pages)
	}
	stream := pdfTextStreams(t, pdf)
	for _, prefix := range []string{"Merge", "Left", "Right"} {
		var encoded []byte
		for _, c := range prefix {
			encoded = append(encoded, 0, byte(c))
		}
		expected := 8
		if prefix == "Merge" {
			expected = 6
		}
		if count := bytes.Count(stream, encoded); count != expected {
			t.Errorf("%s: %d appearances, expected %d", prefix, count, expected)
		}
	}
}

func TestTableCellShadingRendersBehindText(t *testing.T) {
	cell := docCell{Span: 1, Width: 2000, Fill: "D6EAF8", Paragraphs: []docParagraph{{Runs: []docRun{{Text: "Header", Size: 24}}}}}
	table := docTable{Grid: []int{2000}, Borders: true, Rows: []docRow{{Cells: []docCell{cell}}}}
	doc := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440, Blocks: []docBlock{{Table: &table}}}
	pdf, err := renderDOCX(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	stream := pdfTextStreams(t, pdf)
	background := bytes.Index(stream, []byte("0.839 0.918 0.973 rg"))
	text := bytes.Index(stream, []byte{0, 'H', 0, 'e', 0, 'a', 0, 'd', 0, 'e', 0, 'r'})
	if background < 0 || text < 0 || background > text {
		t.Fatalf("cell background missing or drawn after text: %q", stream)
	}
}

func TestMergedCellShadingContinuesAcrossRows(t *testing.T) {
	start := docCell{Span: 1, Width: 2000, Fill: "D6EAF8", VMerge: "restart", Paragraphs: []docParagraph{{Runs: []docRun{{Text: "Merge", Size: 24}}}}}
	cont := docCell{Span: 1, Width: 2000, VMerge: "continue", Paragraphs: []docParagraph{{Runs: []docRun{{Text: "", Size: 24}}}}}
	table := docTable{Grid: []int{2000}, Rows: []docRow{{Cells: []docCell{start}}, {Cells: []docCell{cont}}}}
	doc := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440, Blocks: []docBlock{{Table: &table}}}
	pdf, err := renderDOCX(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	stream := pdfTextStreams(t, pdf)
	if got := bytes.Count(stream, []byte("0.839 0.918 0.973 rg")); got != 2 {
		t.Fatalf("expected fill for both portions, got %d", got)
	}
}

func TestTableRespectsSpecifiedRowHeights(t *testing.T) {
	d := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440}
	r, err := newRenderer(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	cell := docCell{Span: 1, Width: 2000, Paragraphs: []docParagraph{{Runs: []docRun{{Text: "Content", Size: 24}}}}}
	table := docTable{Grid: []int{2000}}
	for _, tc := range []struct {
		rule   string
		height int
		want   float64
	}{{"atLeast", 800, 40}, {"exact", 200, 10}, {"atLeast", 100, 13.8}} {
		_, h := r.tableRowLayout(&table, &docRow{Cells: []docCell{cell}, Height: tc.height, HeightRule: tc.rule}, 0)
		if math.Abs(h-tc.want) > 0.01 {
			t.Errorf("%s height=%v want %v", tc.rule, h, tc.want)
		}
	}
}

func TestExactHeightClipsCellContents(t *testing.T) {
	cell := docCell{Span: 1, Width: 2000, Paragraphs: []docParagraph{{Runs: []docRun{{Text: "Too tall", Size: 48}}}}}
	table := docTable{Grid: []int{2000}, Rows: []docRow{{Cells: []docCell{cell}, Height: 100, HeightRule: "exact"}}}
	doc := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440, Blocks: []docBlock{{Table: &table}}}
	pdf, err := renderDOCX(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	stream := pdfTextStreams(t, pdf)
	if !bytes.Contains(stream, []byte(" W n")) {
		t.Fatal("exact height must clip cell content")
	}
}

func TestTableOnlyTopBorderIsRendered(t *testing.T) {
	node, err := parseXML(strings.NewReader(`<tbl><tblPr><tblBorders><top val="single" sz="16" color="FF0000"/><bottom val="nil"/><left val="nil"/><right val="nil"/><insideH val="nil"/><insideV val="nil"/></tblBorders></tblPr><tblGrid><gridCol w="2000"/></tblGrid><tr><tc><p><r><t>Cell</t></r></p></tc></tr></tbl>`))
	if err != nil {
		t.Fatal(err)
	}
	table := parseTable(node, 0, nil)
	doc := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440, Blocks: []docBlock{{Table: &table}}}
	pdf, err := renderDOCX(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	stream := pdfTextStreams(t, pdf)
	if !bytes.Contains(stream, []byte("1.000 0.000 0.000 RG")) || !bytes.Contains(stream, []byte("2.00 w")) {
		t.Fatalf("missing red 2pt top border: %q", stream)
	}
	if bytes.Contains(stream, []byte(" re S")) || bytes.Count(stream, []byte(" l S")) != 1 {
		t.Fatalf("unexpected extra cell borders: %q", stream)
	}
}

func TestDashedTableAndDoubleParagraphBorders(t *testing.T) {
	node, err := parseXML(strings.NewReader(`<tbl><tblPr><tblBorders><top val="dashed" sz="8" color="FF0000"/></tblBorders></tblPr><tblGrid><gridCol w="2000"/></tblGrid><tr><tc><p><r><t>Cell</t></r></p></tc></tr></tbl>`))
	if err != nil {
		t.Fatal(err)
	}
	table := parseTable(node, 0, nil)
	pnode, err := parseXML(strings.NewReader(`<p><pPr><pBdr><bottom val="double" sz="24" color="0000FF"/></pBdr></pPr><r><t>Paragraph</t></r></p>`))
	if err != nil {
		t.Fatal(err)
	}
	p := parseParagraph(pnode, 0, nil)
	d := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440, Blocks: []docBlock{{Table: &table}, {Paragraph: &p}}}
	pdf, err := renderDOCX(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	stream := pdfTextStreams(t, pdf)
	if !bytes.Contains(stream, []byte("[4.00 2.00] 0.00 d")) || !bytes.Contains(stream, []byte("[] 0.00 d")) {
		t.Fatal("dashed border pattern missing or not reset")
	}
	if n := bytes.Count(stream, []byte(" l S")); n != 3 {
		t.Fatalf("expected dashed line plus two double-border strokes, got %d", n)
	}
	if !bytes.Contains(stream, []byte("1.000 0.000 0.000 RG")) || !bytes.Contains(stream, []byte("0.000 0.000 1.000 RG")) {
		t.Fatal("border colors missing")
	}
}

func TestExplicitTopBorderDoesNotEnableUndeclaredEdges(t *testing.T) {
	node, err := parseXML(strings.NewReader(`<tbl><tblPr><tblBorders><top val="single"/></tblBorders></tblPr><tblGrid><gridCol w="2000"/></tblGrid><tr><tc><p><r><t>Cell</t></r></p></tc></tr></tbl>`))
	if err != nil {
		t.Fatal(err)
	}
	table := parseTable(node, 0, nil)
	doc := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440, Blocks: []docBlock{{Table: &table}}}
	pdf, err := renderDOCX(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	stream := pdfTextStreams(t, pdf)
	if lines := bytes.Count(stream, []byte(" l S")); lines != 1 {
		t.Fatalf("expected only one top border, got %d: %q", lines, stream)
	}
}

func TestExplicitOuterAndInnerBordersUseIndependentStyles(t *testing.T) {
	node, err := parseXML(strings.NewReader(`<tbl><tblPr><tblBorders><top val="single" color="FF0000"/><bottom val="single" color="FF0000"/><left val="single" color="FF0000"/><right val="single" color="FF0000"/><insideH val="single" color="0000FF"/><insideV val="single" color="0000FF"/></tblBorders></tblPr><tblGrid><gridCol w="2000"/><gridCol w="2000"/></tblGrid><tr><tc><p><r><t>A</t></r></p></tc><tc><p><r><t>B</t></r></p></tc></tr><tr><tc><p><r><t>C</t></r></p></tc><tc><p><r><t>D</t></r></p></tc></tr></tbl>`))
	if err != nil {
		t.Fatal(err)
	}
	table := parseTable(node, 0, nil)
	doc := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440, Blocks: []docBlock{{Table: &table}}}
	pdf, err := renderDOCX(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	stream := pdfTextStreams(t, pdf)
	if red, blue := bytes.Count(stream, []byte("1.000 0.000 0.000 RG")), bytes.Count(stream, []byte("0.000 0.000 1.000 RG")); red != 8 || blue != 4 {
		t.Fatalf("expected 8 outer and 4 inner border segments, got %d and %d", red, blue)
	}
}

func TestCellBorderOverridesTableBorder(t *testing.T) {
	node, err := parseXML(strings.NewReader(`<tbl><tblPr><tblBorders><top val="single" sz="4" color="000000"/><bottom val="single" sz="4" color="000000"/><left val="single" sz="4" color="000000"/><right val="single" sz="4" color="000000"/></tblBorders></tblPr><tblGrid><gridCol w="2000"/></tblGrid><tr><tc><tcPr><tcBorders><top val="single" sz="16" color="FF0000"/><bottom val="nil"/></tcBorders></tcPr><p><r><t>Cell</t></r></p></tc></tr></tbl>`))
	if err != nil {
		t.Fatal(err)
	}
	table := parseTable(node, 0, nil)
	doc := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440, Blocks: []docBlock{{Table: &table}}}
	pdf, err := renderDOCX(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	stream := pdfTextStreams(t, pdf)
	if !bytes.Contains(stream, []byte("1.000 0.000 0.000 RG")) || !bytes.Contains(stream, []byte("2.00 w")) {
		t.Fatalf("cell override missing: %q", stream)
	}
	if got := bytes.Count(stream, []byte(" l S")); got != 3 {
		t.Fatalf("expected left/right/top only, got %d: %q", got, stream)
	}
}

func TestSharedCellBorderCanComeFromNeighbor(t *testing.T) {
	node, err := parseXML(strings.NewReader(`<tbl><tblGrid><gridCol w="2000"/><gridCol w="2000"/></tblGrid><tr><tc><p><r><t>A</t></r></p></tc><tc><tcPr><tcBorders><left val="single" sz="8" color="FF0000"/></tcBorders></tcPr><p><r><t>B</t></r></p></tc></tr></tbl>`))
	if err != nil {
		t.Fatal(err)
	}
	table := parseTable(node, 0, nil)
	doc := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440, Blocks: []docBlock{{Table: &table}}}
	pdf, err := renderDOCX(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	stream := pdfTextStreams(t, pdf)
	if lines := bytes.Count(stream, []byte(" l S")); lines != 1 || !bytes.Contains(stream, []byte("1.000 0.000 0.000 RG")) {
		t.Fatalf("shared cell border missing or duplicated: %q", stream)
	}
}

func TestSharedHorizontalBorderUsesUpperCellBottom(t *testing.T) {
	node, err := parseXML(strings.NewReader(`<tbl><tblGrid><gridCol w="2000"/></tblGrid><tr><tc><tcPr><tcBorders><bottom val="single" sz="8" color="FF0000"/></tcBorders></tcPr><p><r><t>Upper</t></r></p></tc></tr><tr><tc><p><r><t>Lower</t></r></p></tc></tr></tbl>`))
	if err != nil {
		t.Fatal(err)
	}
	table := parseTable(node, 0, nil)
	doc := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440, Blocks: []docBlock{{Table: &table}}}
	pdf, err := renderDOCX(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	stream := pdfTextStreams(t, pdf)
	if lines := bytes.Count(stream, []byte(" l S")); lines != 1 || !bytes.Contains(stream, []byte("1.000 0.000 0.000 RG")) {
		t.Fatalf("shared horizontal border missing or duplicated: %q", stream)
	}
}

func TestConflictingSharedCellBordersPreferThicker(t *testing.T) {
	node, err := parseXML(strings.NewReader(`<tbl><tblGrid><gridCol w="2000"/><gridCol w="2000"/></tblGrid><tr><tc><tcPr><tcBorders><right val="single" sz="4" color="FF0000"/></tcBorders></tcPr><p><r><t>A</t></r></p></tc><tc><tcPr><tcBorders><left val="single" sz="16" color="0000FF"/></tcBorders></tcPr><p><r><t>B</t></r></p></tc></tr></tbl>`))
	if err != nil {
		t.Fatal(err)
	}
	table := parseTable(node, 0, nil)
	doc := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440, Blocks: []docBlock{{Table: &table}}}
	pdf, err := renderDOCX(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	stream := pdfTextStreams(t, pdf)
	if !bytes.Contains(stream, []byte("0.000 0.000 1.000 RG")) || !bytes.Contains(stream, []byte("2.00 w")) || bytes.Contains(stream, []byte("1.000 0.000 0.000 RG")) {
		t.Fatalf("thicker neighbor border not used: %q", stream)
	}
}

func TestHorizontalBorderSegmentsFollowMergedColumns(t *testing.T) {
	node, err := parseXML(strings.NewReader(`<tbl><tblGrid><gridCol w="2000"/><gridCol w="2000"/></tblGrid><tr><tc><tcPr><tcBorders><bottom val="single" color="FF0000"/></tcBorders></tcPr><p><r><t>A</t></r></p></tc><tc><tcPr><tcBorders><bottom val="single" color="0000FF"/></tcBorders></tcPr><p><r><t>B</t></r></p></tc></tr><tr><tc><tcPr><gridSpan val="2"/></tcPr><p><r><t>C</t></r></p></tc></tr></tbl>`))
	if err != nil {
		t.Fatal(err)
	}
	table := parseTable(node, 0, nil)
	doc := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440, Blocks: []docBlock{{Table: &table}}}
	pdf, err := renderDOCX(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	stream := pdfTextStreams(t, pdf)
	if lines := bytes.Count(stream, []byte(" l S")); lines != 2 || !bytes.Contains(stream, []byte("1.000 0.000 0.000 RG")) || !bytes.Contains(stream, []byte("0.000 0.000 1.000 RG")) {
		t.Fatalf("merged shared border must retain both segments: %q", stream)
	}
}

func TestKeepLinesMovesParagraphToNextPage(t *testing.T) {
	doc := docDocument{PageWidth: 4000, PageHeight: 4000, MarginLeft: 400, MarginRight: 400, MarginTop: 400, MarginBottom: 400}
	r, err := newRenderer(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	r.y = 150
	p := docParagraph{KeepLines: true, Runs: []docRun{{Text: "first line\nsecond line\nthird line", Size: 24}}}
	r.y = r.drawParagraph(p, r.left, r.y, r.pageWidth-r.left-r.right, true)
	if r.pdf.PageNo() != 2 {
		t.Fatalf("expected paragraph on second page, got page %d", r.pdf.PageNo())
	}
	if r.y > r.top+50 {
		t.Fatalf("paragraph was split rather than moved: y=%v", r.y)
	}
}

func TestKeepNextMovesHeadingWithFollowingParagraph(t *testing.T) {
	d := docDocument{PageWidth: 4000, PageHeight: 4000, MarginLeft: 400, MarginRight: 400, MarginTop: 400, MarginBottom: 400}
	r, err := newRenderer(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	r.y = 145
	heading := docParagraph{KeepNext: true, Runs: []docRun{{Text: "Heading", Size: 24}}}
	following := docParagraph{Runs: []docRun{{Text: "first\nsecond", Size: 24}}}
	blocks := []docBlock{{Paragraph: &heading}, {Paragraph: &following}}
	r.keepWithNext(blocks, 0)
	if r.pdf.PageNo() != 2 || r.y != r.top {
		t.Fatalf("heading and following paragraph should move together: page=%d y=%v", r.pdf.PageNo(), r.y)
	}
}

func TestParagraphLineSpacingRules(t *testing.T) {
	d := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440}
	r, err := newRenderer(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		rule string
		line int
		want float64
	}{{"auto", 240, 13.8}, {"auto", 480, 27.6}, {"atLeast", 400, 20}, {"atLeast", 100, 13.8}, {"exact", 200, 10}} {
		p := docParagraph{Line: tc.line, LineRule: tc.rule, Runs: []docRun{{Text: "first\nsecond", Size: 24}}}
		lines := r.lines(p, 300)
		if len(lines) != 2 || math.Abs(lines[0].height-tc.want) > 0.01 || math.Abs(lines[1].height-tc.want) > 0.01 {
			t.Errorf("%s %d: got %+v want %v", tc.rule, tc.line, lines, tc.want)
		}
	}
}

func TestDoubleLineSpacingChangesPDFTextPositions(t *testing.T) {
	p := docParagraph{Line: 480, LineRule: "auto", Runs: []docRun{{Text: "First\nSecond", Size: 24}}}
	doc := docDocument{PageWidth: 11906, PageHeight: 16838, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440, Blocks: []docBlock{{Paragraph: &p}}}
	pdf, err := renderDOCX(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	stream := pdfTextStreams(t, pdf)
	positions := regexp.MustCompile(`BT [0-9.]+ ([0-9.]+) Td \(`).FindAllSubmatch(stream, -1)
	if len(positions) < 2 {
		t.Fatalf("missing PDF text positions: %q", stream)
	}
	y1, err := strconv.ParseFloat(string(positions[0][1]), 64)
	if err != nil {
		t.Fatal(err)
	}
	y2, err := strconv.ParseFloat(string(positions[1][1]), 64)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs((y1-y2)-27.6) > 0.02 {
		t.Fatalf("line distance %.2f, expected 27.6", y1-y2)
	}
}

func TestMultipleFooterParagraphsAreStacked(t *testing.T) {
	paragraph := func(s string) docParagraph { return docParagraph{Runs: []docRun{{Text: s, Size: 24}}} }
	d := docDocument{PageWidth: 8000, PageHeight: 10000, FooterDistance: 400, Footer: []docParagraph{paragraph("First"), paragraph("Second")}}
	pdf, err := renderDOCX(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	positions := regexp.MustCompile(`BT [0-9.]+ ([0-9.]+) Td \(`).FindAllSubmatch(pdfTextStreams(t, pdf), -1)
	if len(positions) != 2 {
		t.Fatalf("expected two footer lines, got %d", len(positions))
	}
	first, _ := strconv.ParseFloat(string(positions[0][1]), 64)
	second, _ := strconv.ParseFloat(string(positions[1][1]), 64)
	if math.Abs(first-second-13.8) > 0.02 {
		t.Fatalf("footer paragraphs overlap or have incorrect spacing: %v, %v", first, second)
	}
}

func TestCharacterSpacingAffectsLayoutAndPDF(t *testing.T) {
	d := docDocument{PageWidth: 8000, PageHeight: 10000}
	r, err := newRenderer(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	plain := r.lines(docParagraph{Runs: []docRun{{Text: "ABCD", Size: 24}}}, 300)[0].width
	spaced := docParagraph{Runs: []docRun{{Text: "ABCD", Size: 24, CharacterSpacing: -4}}}
	width := r.lines(spaced, 300)[0].width
	if math.Abs(plain-width-0.8) > 0.001 {
		t.Fatalf("character spacing not measured: %v, %v", plain, width)
	}
	d.Blocks = []docBlock{{Paragraph: &spaced}}
	pdf, err := renderDOCX(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	stream := pdfTextStreams(t, pdf)
	if !bytes.Contains(stream, []byte("BT -0.2000 Tc ET")) || !bytes.Contains(stream, []byte("BT 0 Tc ET")) {
		t.Fatal("character spacing missing or not reset")
	}
}

func TestFootnoteReservesSpaceWhenReferenceMovesPage(t *testing.T) {
	for _, inTable := range []bool{false, true} {
		t.Run(fmt.Sprintf("table=%v", inTable), func(t *testing.T) {
			filler := docParagraph{Runs: []docRun{{Text: strings.Repeat("filler\n", 10), Size: 24}}}
			reference := docParagraph{Runs: []docRun{{Text: "Reference", Size: 24}, {FootnoteID: "42", Size: 24}}}
			note := docParagraph{Runs: []docRun{{FootnoteMark: true, Size: 20}, {Text: "FootnoteContent", Size: 20}}}
			d := docDocument{PageWidth: 4000, PageHeight: 4000, MarginLeft: 400, MarginRight: 400, MarginTop: 400, MarginBottom: 400, Footnotes: map[string][]docBlock{"42": {{Paragraph: &note}}}, Blocks: []docBlock{{Paragraph: &filler}}}
			if inTable {
				table := docTable{Grid: []int{3200}, Rows: []docRow{{Cells: []docCell{{Span: 1, Width: 3200, Paragraphs: []docParagraph{reference}}}}}}
				d.Blocks = append(d.Blocks, docBlock{Table: &table})
			} else {
				d.Blocks = append(d.Blocks, docBlock{Paragraph: &reference})
			}
			pdf, err := renderDOCX(context.Background(), d)
			if err != nil {
				t.Fatal(err)
			}
			if pages := len(regexp.MustCompile(`/Type\s*/Page\b`).FindAll(pdf, -1)); pages != 2 {
				t.Fatalf("expected reference and note to move to page 2, got %d pages", pages)
			}
			stream := pdfTextStreams(t, pdf)
			text := []byte{0, 'F', 0, 'o', 0, 'o', 0, 't', 0, 'n', 0, 'o', 0, 't', 0, 'e', 0, 'C', 0, 'o', 0, 'n', 0, 't', 0, 'e', 0, 'n', 0, 't'}
			if n := bytes.Count(stream, text); n != 1 {
				t.Fatalf("footnote content occurs %d times", n)
			}
			var pageStreams [][]byte
			for _, part := range regexp.MustCompile(`(?s)stream\r?\n(.*?)\r?\nendstream`).FindAllSubmatch(pdf, -1) {
				zr, err := zlib.NewReader(bytes.NewReader(part[1]))
				if err != nil {
					continue
				}
				data, err := io.ReadAll(zr)
				zr.Close()
				if err != nil {
					t.Fatal(err)
				}
				if bytes.Contains(data, []byte(" Tj")) {
					pageStreams = append(pageStreams, data)
				}
			}
			referenceText := []byte{0, 'R', 0, 'e', 0, 'f', 0, 'e', 0, 'r', 0, 'e', 0, 'n', 0, 'c', 0, 'e'}
			if len(pageStreams) != 2 || bytes.Contains(pageStreams[0], text) || !bytes.Contains(pageStreams[1], text) || !bytes.Contains(pageStreams[1], referenceText) {
				t.Fatal("reference and footnote must appear together on the second page")
			}
		})
	}
}

func TestLongFootnoteContinuesAcrossPages(t *testing.T) {
	p := docParagraph{Runs: []docRun{{FootnoteID: "1", Size: 24}}}
	note := docParagraph{Runs: []docRun{{FootnoteMark: true, Size: 20}, {Text: strings.Repeat("line\n", 30), Size: 20}}}
	d := docDocument{PageWidth: 4000, PageHeight: 4000, MarginTop: 400, MarginBottom: 400, Footnotes: map[string][]docBlock{"1": {{Paragraph: &note}}}, Blocks: []docBlock{{Paragraph: &p}}}
	pdf, err := renderDOCX(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	if pages := len(regexp.MustCompile(`/Type\s*/Page\b`).FindAll(pdf, -1)); pages < 3 {
		t.Fatalf("expected footnote to continue across pages, got %d", pages)
	}
	if n := bytes.Count(pdfTextStreams(t, pdf), []byte{0, 'l', 0, 'i', 0, 'n', 0, 'e'}); n != 30 {
		t.Fatalf("expected 30 footnote lines, got %d", n)
	}
}

func TestFootnoteExplicitPageBreak(t *testing.T) {
	p := docParagraph{Runs: []docRun{{Text: "Reference", Size: 24}, {FootnoteID: "1", Size: 24}}}
	note := docParagraph{Runs: []docRun{{FootnoteMark: true, Size: 20}, {Text: "BeforeBreak", Size: 20}, {PageBreak: true}, {Text: "AfterBreak", Size: 20}}}
	d := docDocument{PageWidth: 4000, PageHeight: 4000, MarginTop: 400, MarginBottom: 400, Footnotes: map[string][]docBlock{"1": {{Paragraph: &note}}}, Blocks: []docBlock{{Paragraph: &p}}}
	pdf, err := renderDOCX(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	var pageStreams [][]byte
	for _, part := range regexp.MustCompile(`(?s)stream\r?\n(.*?)\r?\nendstream`).FindAllSubmatch(pdf, -1) {
		zr, err := zlib.NewReader(bytes.NewReader(part[1]))
		if err != nil {
			continue
		}
		data, err := io.ReadAll(zr)
		zr.Close()
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte(" Tj")) {
			pageStreams = append(pageStreams, data)
		}
	}
	encode := func(s string) []byte {
		var result []byte
		for _, ch := range s {
			result = append(result, 0, byte(ch))
		}
		return result
	}
	if len(pageStreams) != 2 || !bytes.Contains(pageStreams[0], encode("BeforeBreak")) || bytes.Contains(pageStreams[0], encode("AfterBreak")) || !bytes.Contains(pageStreams[1], encode("AfterBreak")) {
		t.Fatal("footnote text must appear on the correct side of its explicit page break")
	}
}

func TestFootnoteTableCellPageBreakReturnsError(t *testing.T) {
	p := docParagraph{Runs: []docRun{{FootnoteID: "1", Size: 24}}}
	cell := docCell{Span: 1, Width: 3000, Paragraphs: []docParagraph{{Runs: []docRun{{Text: "First"}, {PageBreak: true}, {Text: "Second"}}}}}
	table := docTable{Grid: []int{3000}, Rows: []docRow{{Cells: []docCell{cell}}}}
	d := docDocument{PageWidth: 4000, PageHeight: 4000, MarginTop: 400, MarginBottom: 400, Footnotes: map[string][]docBlock{"1": {{Table: &table}}}, Blocks: []docBlock{{Paragraph: &p}}}
	if _, err := renderDOCX(context.Background(), d); err == nil || !strings.Contains(err.Error(), "page break inside a footnote table cell") {
		t.Fatalf("expected explicit error for page break in a cell, got %v", err)
	}
}

func TestFootnoteTableRowsContinueAcrossPages(t *testing.T) {
	p := docParagraph{Runs: []docRun{{Text: "Reference", Size: 24}, {FootnoteID: "1", Size: 24}}}
	table := docTable{Grid: []int{3000}, Borders: true}
	for i := 0; i < 25; i++ {
		cell := docCell{Span: 1, Width: 3000, Paragraphs: []docParagraph{{Runs: []docRun{{Text: fmt.Sprintf("NoteRow%02d", i), Size: 20}}}}}
		table.Rows = append(table.Rows, docRow{Cells: []docCell{cell}})
	}
	intro := docParagraph{Runs: []docRun{{FootnoteMark: true, Size: 20}}}
	d := docDocument{PageWidth: 4000, PageHeight: 4000, MarginLeft: 400, MarginRight: 400, MarginTop: 400, MarginBottom: 400, Footnotes: map[string][]docBlock{"1": {{Paragraph: &intro}, {Table: &table}}}, Blocks: []docBlock{{Paragraph: &p}}}
	pdf, err := renderDOCX(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	if pages := len(regexp.MustCompile(`/Type\s*/Page\b`).FindAll(pdf, -1)); pages < 3 {
		t.Fatalf("expected multiple pages, got %d", pages)
	}
	stream := pdfTextStreams(t, pdf)
	for i := 0; i < 25; i++ {
		var encoded []byte
		for _, ch := range fmt.Sprintf("NoteRow%02d", i) {
			encoded = append(encoded, 0, byte(ch))
		}
		if n := bytes.Count(stream, encoded); n != 1 {
			t.Fatalf("row %d appears %d times", i, n)
		}
	}
}

func TestLongFootnoteAndBodyBothContinue(t *testing.T) {
	p := docParagraph{Runs: []docRun{{Text: "Reference", Size: 24}, {FootnoteID: "1", Size: 24}}}
	body := docParagraph{Runs: []docRun{{Text: strings.Repeat("bodyline\n", 40), Size: 24}}}
	note := docParagraph{Runs: []docRun{{FootnoteMark: true, Size: 20}, {Text: strings.Repeat("noteline\n", 30), Size: 20}}}
	d := docDocument{PageWidth: 4000, PageHeight: 4000, MarginLeft: 400, MarginRight: 400, MarginTop: 400, MarginBottom: 400, Footnotes: map[string][]docBlock{"1": {{Paragraph: &note}}}, Blocks: []docBlock{{Paragraph: &p}, {Paragraph: &body}}}
	pdf, err := renderDOCX(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	stream := pdfTextStreams(t, pdf)
	for word, want := range map[string]int{"bodyline": 40, "noteline": 30} {
		var encoded []byte
		for _, ch := range word {
			encoded = append(encoded, 0, byte(ch))
		}
		if n := bytes.Count(stream, encoded); n != want {
			t.Fatalf("%s appears %d times, expected %d", word, n, want)
		}
	}
}

func TestFootnoteTallRowContinuesAcrossPages(t *testing.T) {
	p := docParagraph{Runs: []docRun{{FootnoteID: "1", Size: 24}}}
	cell := docCell{Span: 1, Width: 3000, Paragraphs: []docParagraph{{Runs: []docRun{{Text: strings.Repeat("line\n", 30), Size: 20}}}}}
	table := docTable{Grid: []int{3000}, Rows: []docRow{{Cells: []docCell{cell}}}}
	d := docDocument{PageWidth: 4000, PageHeight: 4000, MarginTop: 400, MarginBottom: 400, Footnotes: map[string][]docBlock{"1": {{Table: &table}}}, Blocks: []docBlock{{Paragraph: &p}}}
	pdf, err := renderDOCX(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	if pages := len(regexp.MustCompile(`/Type\s*/Page\b`).FindAll(pdf, -1)); pages < 3 {
		t.Fatalf("expected multiple pages, got %d", pages)
	}
	if n := bytes.Count(pdfTextStreams(t, pdf), []byte{0, 'l', 0, 'i', 0, 'n', 0, 'e'}); n != 30 {
		t.Fatalf("expected 30 lines in split row, got %d", n)
	}
}

func TestFootnoteTallRowWithDifferentCellLineHeights(t *testing.T) {
	p := docParagraph{Runs: []docRun{{FootnoteID: "1", Size: 24}}}
	cell := func(word string, size int) docCell {
		return docCell{Span: 1, Width: 1500, Paragraphs: []docParagraph{{Runs: []docRun{{Text: strings.Repeat(word+"\n", 30), Size: size}}}}}
	}
	table := docTable{Grid: []int{1500, 1500}, Borders: true, Rows: []docRow{{Cells: []docCell{cell("leftline", 20), cell("rightline", 24)}}}}
	d := docDocument{PageWidth: 4000, PageHeight: 4000, MarginTop: 400, MarginBottom: 400, Footnotes: map[string][]docBlock{"1": {{Table: &table}}}, Blocks: []docBlock{{Paragraph: &p}}}
	pdf, err := renderDOCX(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	stream := pdfTextStreams(t, pdf)
	for _, word := range []string{"leftline", "rightline"} {
		var encoded []byte
		for _, ch := range word {
			encoded = append(encoded, 0, byte(ch))
		}
		if n := bytes.Count(stream, encoded); n != 30 {
			t.Fatalf("%s appears %d times", word, n)
		}
	}
}

func TestFootnoteTableDoesNotDrawBordersBetweenLines(t *testing.T) {
	p := docParagraph{Runs: []docRun{{FootnoteID: "1", Size: 24}}}
	cell := docCell{Span: 1, Width: 3000, Paragraphs: []docParagraph{{Runs: []docRun{{Text: "One\nTwo\nThree", Size: 20}}}}}
	table := docTable{Grid: []int{3000}, Borders: true, Rows: []docRow{{Cells: []docCell{cell}}}}
	d := docDocument{PageWidth: 4000, PageHeight: 5000, MarginTop: 400, MarginBottom: 400, Footnotes: map[string][]docBlock{"1": {{Table: &table}}}, Blocks: []docBlock{{Paragraph: &p}}}
	pdf, err := renderDOCX(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	if count := bytes.Count(pdfTextStreams(t, pdf), []byte(" re S")); count != 1 {
		t.Fatalf("expected one cell border, got %d", count)
	}
}

func TestFootnoteVerticalMergeAcrossPages(t *testing.T) {
	paragraphs := func(prefix string, count int) []docParagraph {
		var result []docParagraph
		for i := 0; i < count; i++ {
			result = append(result, docParagraph{Runs: []docRun{{Text: fmt.Sprintf("%s%02d", prefix, i), Size: 24}}})
		}
		return result
	}
	merged := docCell{Span: 1, Width: 2000, VMerge: "restart", VerticalAlign: "center", Paragraphs: paragraphs("Merge", 7)}
	next := docCell{Span: 1, Width: 2000, VMerge: "continue"}
	table := docTable{Grid: []int{2000, 2000}, Borders: true, Rows: []docRow{
		{Cells: []docCell{merged, {Span: 1, Width: 2000, Paragraphs: paragraphs("First", 8)}}},
		{Cells: []docCell{next, {Span: 1, Width: 2000, Paragraphs: paragraphs("Second", 8)}}},
	}}
	p := docParagraph{Runs: []docRun{{Text: "Reference", Size: 24}, {FootnoteID: "1", Size: 24}}}
	d := docDocument{PageWidth: 5000, PageHeight: 4000, MarginLeft: 400, MarginRight: 400, MarginTop: 400, MarginBottom: 400, Footnotes: map[string][]docBlock{"1": {{Table: &table}}}, Blocks: []docBlock{{Paragraph: &p}}}
	r, err := newRenderer(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	rows := r.planTableRows(&table, 0)
	boundary := rows[0].height
	content, start := rows[0].cells[0].contentAndOffset(boundary)
	var spans []lineInterval
	r.collectCellIntervals(content, math.Max(rows[0].cells[0].w-10.8, 1), start, &spans)
	crosses := false
	for _, span := range spans {
		if span.start < boundary-0.001 && span.end > boundary+0.001 {
			crosses = true
		}
	}
	if !crosses {
		t.Fatal("test setup needs a merged-cell line crossing the row boundary")
	}
	parts, err := r.footnoteSlices("1", 210)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range parts {
		if math.Abs(part.offset+part.height-boundary) < 0.001 {
			t.Fatal("row boundary cuts through a merged-cell line")
		}
	}
	pdf, err := renderDOCX(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	if pages := len(regexp.MustCompile(`/Type\s*/Page\b`).FindAll(pdf, -1)); pages < 2 {
		t.Fatalf("expected multiple pages, got %d", pages)
	}
	stream := pdfTextStreams(t, pdf)
	for prefix, want := range map[string]int{"Merge": 7, "First": 8, "Second": 8} {
		var encoded []byte
		for _, ch := range prefix {
			encoded = append(encoded, 0, byte(ch))
		}
		if n := bytes.Count(stream, encoded); n != want {
			t.Fatalf("%s appears %d times, expected %d", prefix, n, want)
		}
	}
}

func TestFootnoteTableIsRenderedInDocumentOrder(t *testing.T) {
	var input bytes.Buffer
	z := zip.NewWriter(&input)
	files := map[string]string{
		"word/document.xml":  `<document><body><p><r><t>Reference</t><footnoteReference id="5"/></r></p></body></document>`,
		"word/footnotes.xml": `<footnotes><footnote id="5" type="normal"><p><r><footnoteRef/><t>BeforeTable</t></r></p><tbl><tblGrid><gridCol w="3000"/></tblGrid><tr><tc><tcPr><tcW w="3000"/></tcPr><p><r><t>CellContent</t></r></p></tc></tr></tbl><p><r><t>AfterTable</t></r></p></footnote></footnotes>`,
	}
	for name, content := range files {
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
	pdf, err := (goEngine{}).Convert(context.Background(), "footnote.docx", input.Bytes(), nil)
	if err != nil {
		t.Fatal(err)
	}
	stream := pdfTextStreams(t, pdf)
	position := -1
	for _, word := range []string{"BeforeTable", "CellContent", "AfterTable"} {
		var encoded []byte
		for _, ch := range word {
			encoded = append(encoded, 0, byte(ch))
		}
		if bytes.Count(stream, encoded) != 1 {
			t.Fatalf("%s missing or duplicated", word)
		}
		next := bytes.Index(stream, encoded)
		if next <= position {
			t.Fatalf("%s is out of order", word)
		}
		position = next
	}
}

func TestEndnotesAreNumberedAndRenderedInReferenceOrder(t *testing.T) {
	var input bytes.Buffer
	z := zip.NewWriter(&input)
	files := map[string]string{
		"word/document.xml": `<document><body><p><r><t>Body</t><endnoteReference id="12"/><t> and </t><endnoteReference id="3"/></r></p></body></document>`,
		"word/settings.xml": `<settings><endnotePr><numFmt val="upperRoman"/><numStart val="4"/></endnotePr></settings>`,
		"word/endnotes.xml": `<endnotes><endnote id="3"><p><r><endnoteRef/><t>SecondEndnote</t></r></p></endnote><endnote id="12" type="normal"><p><r><endnoteRef/><t>FirstEndnote</t></r></p></endnote></endnotes>`,
	}
	for name, content := range files {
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
	doc, err := parseDOCX(input.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if err = prepareEndnotes(&doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.EndnoteOrder) != 2 || doc.EndnoteOrder[0] != "12" || doc.EndnoteOrder[1] != "3" {
		t.Fatalf("endnote order %v", doc.EndnoteOrder)
	}
	if doc.Endnotes["12"][0].Paragraph.Runs[0].Text != "IV " || doc.Endnotes["3"][0].Paragraph.Runs[0].Text != "V " {
		t.Fatal("endnote numbering did not honor document settings")
	}
	pdf, err := renderDOCX(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	if pages := len(regexp.MustCompile(`/Type\s*/Page\b`).FindAll(pdf, -1)); pages != 2 {
		t.Fatalf("expected endnotes on second page, got %d", pages)
	}
	stream := pdfTextStreams(t, pdf)
	encode := func(s string) []byte {
		var result []byte
		for _, ch := range s {
			result = append(result, 0, byte(ch))
		}
		return result
	}
	first, second := bytes.Index(stream, encode("FirstEndnote")), bytes.Index(stream, encode("SecondEndnote"))
	if first < 0 || second <= first {
		t.Fatal("endnote content missing or out of order")
	}
}

func TestEndnoteDefaultsToLowerRomanAndRequiresTarget(t *testing.T) {
	p := docParagraph{Runs: []docRun{{EndnoteID: "8"}}}
	note := docParagraph{Runs: []docRun{{EndnoteMark: true}}}
	d := docDocument{Blocks: []docBlock{{Paragraph: &p}}, Endnotes: map[string][]docBlock{"8": {{Paragraph: &note}}}}
	if err := prepareEndnotes(&d); err != nil {
		t.Fatal(err)
	}
	if p.Runs[0].Text != "i" || note.Runs[0].Text != "i " {
		t.Fatalf("unexpected default endnote labels: %q, %q", p.Runs[0].Text, note.Runs[0].Text)
	}
	p.Runs[0].EndnoteID = "missing"
	if err := prepareEndnotes(&d); err == nil {
		t.Fatal("missing endnote target must return an error")
	}
}

func TestFootnoteNumberingUsesDocumentSettings(t *testing.T) {
	var input bytes.Buffer
	z := zip.NewWriter(&input)
	files := map[string]string{
		"word/document.xml":  `<document><body><p><r><t>Body</t><footnoteReference id="9"/><t> and </t><footnoteReference id="2"/></r></p></body></document>`,
		"word/settings.xml":  `<settings><footnotePr><numFmt val="upperRoman"/><numStart val="4"/></footnotePr></settings>`,
		"word/footnotes.xml": `<footnotes><footnote id="2"><p><r><footnoteRef/><t>SecondFootnote</t></r></p></footnote><footnote id="9"><p><r><footnoteRef/><t>FirstFootnote</t></r></p></footnote></footnotes>`,
	}
	for name, content := range files {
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
	d, err := parseDOCX(input.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if err = prepareFootnotes(&d); err != nil {
		t.Fatal(err)
	}
	if d.FootnoteFormat != "upperRoman" || d.FootnoteStart != 4 {
		t.Fatalf("unexpected settings: %s %d", d.FootnoteFormat, d.FootnoteStart)
	}
	if d.Footnotes["9"][0].Paragraph.Runs[0].Text != "IV " || d.Footnotes["2"][0].Paragraph.Runs[0].Text != "V " {
		t.Fatal("footnote labels are incorrect")
	}
	refs := d.Blocks[0].Paragraph.Runs
	if refs[1].Text != "IV" || refs[3].Text != "V" {
		t.Fatalf("references differ from labels: %+v", refs)
	}
	pdf, err := renderDOCX(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(pdfTextStreams(t, pdf), []byte{0, 'I', 0, 'V'}) {
		t.Fatal("formatted footnote label missing from PDF")
	}
}

func TestFootnoteNumberingRestartsAndSectionOverridesDoNotLeak(t *testing.T) {
	var input bytes.Buffer
	z := zip.NewWriter(&input)
	files := map[string]string{
		"word/document.xml":  `<document><body><p><pPr><sectPr><footnotePr><numFmt val="upperRoman"/><numStart val="4"/></footnotePr></sectPr></pPr><r><footnoteReference id="1"/></r></p><p><pPr><sectPr><footnotePr><numFmt val="lowerLetter"/><numStart val="2"/></footnotePr></sectPr></pPr><r><footnoteReference id="2"/></r></p><p><r><footnoteReference id="3"/></r></p><sectPr/></body></document>`,
		"word/settings.xml":  `<settings><footnotePr><numFmt val="decimal"/><numStart val="1"/><numRestart val="eachSect"/></footnotePr></settings>`,
		"word/footnotes.xml": `<footnotes><footnote id="1"><p><r><footnoteRef/><t>First</t></r></p></footnote><footnote id="2"><p><r><footnoteRef/><t>Second</t></r></p></footnote><footnote id="3"><p><r><footnoteRef/><t>Third</t></r></p></footnote></footnotes>`,
	}
	for name, content := range files {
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
	d, err := parseDOCX(input.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if err = prepareFootnotes(&d); err != nil {
		t.Fatal(err)
	}
	for i, expected := range []string{"IV", "b", "1"} {
		if got := d.Blocks[i].Paragraph.Runs[0].Text; got != expected {
			t.Fatalf("section %d label %q, expected %q", i+1, got, expected)
		}
		if got := d.Footnotes[strconv.Itoa(i+1)][0].Paragraph.Runs[0].Text; got != expected+" " {
			t.Fatalf("note %d label %q", i+1, got)
		}
	}
	pdf, err := renderDOCX(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	if pages := len(regexp.MustCompile(`/Type\s*/Page\b`).FindAll(pdf, -1)); pages != 3 {
		t.Fatalf("expected three sections on separate pages, got %d", pages)
	}
}

func TestFootnoteNumberingRestartsEachPage(t *testing.T) {
	first := docParagraph{Runs: []docRun{{Text: "First ", Size: 24}, {FootnoteID: "1", Size: 24}, {Text: " second ", Size: 24}, {FootnoteID: "2", Size: 24}}}
	second := docParagraph{PageBreakBefore: true, Runs: []docRun{{Text: "Third ", Size: 24}, {FootnoteID: "3", Size: 24}, {Text: " fourth ", Size: 24}, {FootnoteID: "4", Size: 24}}}
	notes := map[string][]docBlock{}
	for i := 1; i <= 4; i++ {
		p := &docParagraph{Runs: []docRun{{FootnoteMark: true, Size: 20}, {Text: fmt.Sprintf("Note%d", i), Size: 20}}}
		notes[strconv.Itoa(i)] = []docBlock{{Paragraph: p}}
	}
	d := docDocument{PageWidth: 5000, PageHeight: 6000, MarginTop: 400, MarginBottom: 400, MarginLeft: 400, MarginRight: 400, FootnoteRestart: "eachPage", FootnoteStart: 3, Footnotes: notes, Blocks: []docBlock{{Paragraph: &first}, {Paragraph: &second}}}
	pdf, err := renderDOCX(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	if pages := len(regexp.MustCompile(`/Type\s*/Page\b`).FindAll(pdf, -1)); pages != 2 {
		t.Fatalf("expected two pages, got %d", pages)
	}
	for _, tc := range []struct {
		id    string
		ref   *docRun
		label string
	}{{"1", &first.Runs[1], "3"}, {"2", &first.Runs[3], "4"}, {"3", &second.Runs[1], "3"}, {"4", &second.Runs[3], "4"}} {
		if tc.ref.Text != tc.label || notes[tc.id][0].Paragraph.Runs[0].Text != tc.label+" " {
			t.Fatalf("note %s: reference %q, marker %q", tc.id, tc.ref.Text, notes[tc.id][0].Paragraph.Runs[0].Text)
		}
	}
}

func TestPageFootnoteNumberingFollowsReferenceMovedByPagination(t *testing.T) {
	first := docParagraph{Runs: []docRun{{Text: "First", Size: 24}, {FootnoteID: "1", Size: 24}}}
	filler := docParagraph{Runs: []docRun{{Text: strings.Repeat("filler\n", 8), Size: 24}}}
	second := docParagraph{Runs: []docRun{{Text: "Second", Size: 24}, {FootnoteID: "2", Size: 24}}}
	note1 := docParagraph{Runs: []docRun{{FootnoteMark: true, Size: 20}, {Text: "FirstNote", Size: 20}}}
	note2 := docParagraph{Runs: []docRun{{FootnoteMark: true, Size: 20}, {Text: "SecondNote", Size: 20}}}
	d := docDocument{PageWidth: 4000, PageHeight: 4000, MarginTop: 400, MarginBottom: 400, FootnoteRestart: "eachPage", Footnotes: map[string][]docBlock{"1": {{Paragraph: &note1}}, "2": {{Paragraph: &note2}}}, Blocks: []docBlock{{Paragraph: &first}, {Paragraph: &filler}, {Paragraph: &second}}}
	pdf, err := renderDOCX(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	if pages := len(regexp.MustCompile(`/Type\s*/Page\b`).FindAll(pdf, -1)); pages < 2 {
		t.Fatalf("expected a page break, got %d pages", pages)
	}
	if first.Runs[1].Text != "1" || second.Runs[1].Text != "1" || note2.Runs[0].Text != "1 " {
		t.Fatalf("moved reference has stale number: %q %q %q", first.Runs[1].Text, second.Runs[1].Text, note2.Runs[0].Text)
	}
}

func TestFootnoteNumberingContinuesAcrossSections(t *testing.T) {
	first := docParagraph{Runs: []docRun{{FootnoteID: "1"}}}
	second := docParagraph{Runs: []docRun{{FootnoteID: "2"}}}
	note1, note2 := docParagraph{Runs: []docRun{{FootnoteMark: true}}}, docParagraph{Runs: []docRun{{FootnoteMark: true}}}
	d := docDocument{FootnoteStart: 4, FootnoteRestart: "continuous", Sections: []docSection{{}, {}}, Footnotes: map[string][]docBlock{"1": {{Paragraph: &note1}}, "2": {{Paragraph: &note2}}}, Blocks: []docBlock{{Paragraph: &first, EndsSection: true}, {Paragraph: &second}}}
	if err := prepareFootnotes(&d); err != nil {
		t.Fatal(err)
	}
	if first.Runs[0].Text != "4" || second.Runs[0].Text != "5" {
		t.Fatalf("unexpected continuous numbering: %q, %q", first.Runs[0].Text, second.Runs[0].Text)
	}
}

func TestInternalBookmarkLinkTargetsLaterPage(t *testing.T) {
	var input bytes.Buffer
	z := zip.NewWriter(&input)
	w, err := z.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.WriteString(w, `<document><body><p><hyperlink anchor="target"><r><t>Jump</t></r></hyperlink></p><p><pPr><pageBreakBefore/></pPr><bookmarkStart id="1" name="target"/><r><t>Target</t></r><bookmarkEnd id="1"/></p></body></document>`)
	if err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	pdf, err := (goEngine{}).Convert(context.Background(), "bookmark.docx", input.Bytes(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(pdf, []byte("/Subtype /Link")) || !bytes.Contains(pdf, []byte("/Dest [")) {
		t.Fatal("missing internal PDF link annotation")
	}
	if !bytes.Contains(pdf, []byte("/Dest [5 0 R /XYZ")) {
		t.Fatal("bookmark must target the second page")
	}
	if bytes.Contains(pdf, []byte("/URI (#target)")) {
		t.Fatal("bookmark must be an internal link, not an external URI")
	}
}

func TestInternalLinkToUnrenderedBookmarkHasNoAnnotation(t *testing.T) {
	p := docParagraph{Runs: []docRun{{Text: "Jump", Link: "#hidden", Size: 24}}}
	d := docDocument{
		PageWidth: 11906, PageHeight: 16838,
		MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440,
		Blocks:   []docBlock{{Paragraph: &p}},
		Sections: []docSection{{Header: []docParagraph{{Runs: []docRun{{Bookmark: "hidden"}}}}}},
	}
	pdf, err := renderDOCX(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(pdf, []byte("/Subtype /Link")) {
		t.Fatal("unrendered destination must not produce an invalid link")
	}
}
