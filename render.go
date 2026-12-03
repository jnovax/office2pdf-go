package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/go-pdf/fpdf"
	"github.com/rivo/uniseg"
	"golang.org/x/image/colornames"
)

//go:embed fonts/*.ttf
var embeddedFonts embed.FS

type fragment struct {
	bookmark                         string
	footnoteID                       string
	text, family, style, link, color string
	size, width                      float64
	characterSpacing                 float64
	underline                        bool
	strike                           bool
	highlight                        string
	baselineShift                    float64
	tab                              bool
	pageNumber                       bool
	pageNumberFormat                 string
	image                            []byte
	imageType                        string
	imageHeight                      float64
	imageLayoutHeight                float64
	actualText                       string
	imageWidth                       float64
	imageCrop                        [4]int
	imageFlip                        [2]bool
	imageRotation                    float64
	imageStroke                      *imageStroke
}
type textLine struct {
	parts         []fragment
	width, height float64
	baseline      float64
	pageBreak     bool
	columnBreak   bool
}
type documentRenderer struct {
	pdf                                                *fpdf.Fpdf
	pageWidth, pageHeight, left, right, top, bottom, y float64
	ctx                                                context.Context
	modernTableAlignment                               bool
	repeatingTableHeader                               bool
	pageNumberOffset                                   int
	pageNumberFormat                                   string
	totalPages                                         int
	totalPagesUsed                                     bool
	columnCount, currentColumn                         int
	columnGap, columnStart, columnLineTop, columnMax   float64
	columnSeparator, columnHasContent                  bool
	header, footer                                     []docParagraph
	firstHeader, firstFooter, evenHeader, evenFooter   []docParagraph
	headerBlocks, footerBlocks                         []docBlock
	firstHeaderBlocks, firstFooterBlocks               []docBlock
	evenHeaderBlocks, evenFooterBlocks                 []docBlock
	titlePage, evenAndOddHeaders                       bool
	sectionStartPage                                   int
	headerDistance, footerDistance                     float64
	foreground                                         []floatingImage
	bookmarks                                          map[string]int
	bookmarkLinks                                      []bookmarkLink
	footnotes                                          map[string][]docBlock
	footnoteReserve                                    map[int]float64
	pageFootnotes                                      map[int][]string
	pageFootnoteMetrics                                map[int]footnotePageMetrics
	pageMetrics                                        map[int]footnotePageMetrics
	footnotePlan                                       map[int][]footnoteSlice
	bodyPageCount                                      int
	finishedFootnotes                                  map[int]bool
}

type footnotePageMetrics struct{ width, height, left, right, top, bottom float64 }
type footnoteSlice struct {
	id                    string
	block                 int
	offset, height, width float64
	pageBreak             bool
}

type bookmarkLink struct {
	name                            string
	page                            int
	x, y, width, height, pageHeight float64
}

func twips(v int) float64 { return float64(v) / 20 }
func fontFamily(name string) string {
	name = strings.ToLower(name)
	switch {
	case strings.Contains(name, "courier"), strings.Contains(name, "mono"):
		return "LiberationMono"
	case strings.Contains(name, "arial"), strings.Contains(name, "sans"), strings.Contains(name, "calibri"):
		return "LiberationSans"
	default:
		return "LiberationSerif"
	}
}
func (r *documentRenderer) setFont(f fragment) { r.pdf.SetFont(f.family, f.style, f.size) }
func rotatedImageBounds(width, height, angle float64) (float64, float64) {
	rad := angle * math.Pi / 180
	c, s := math.Abs(math.Cos(rad)), math.Abs(math.Sin(rad))
	return width*c + height*s, width*s + height*c
}
func newRenderer(ctx context.Context, d docDocument) (*documentRenderer, error) {
	return newRendererWithTotal(ctx, d, 0)
}
func newRendererWithTotal(ctx context.Context, d docDocument, totalPages int) (*documentRenderer, error) {
	w, h := twips(d.PageWidth), twips(d.PageHeight)
	if w <= 0 {
		w = 595.3
	}
	if h <= 0 {
		h = 841.9
	}
	r := &documentRenderer{ctx: ctx, pageWidth: w, pageHeight: h, left: twips(d.MarginLeft), right: twips(d.MarginRight), top: twips(d.MarginTop), bottom: twips(d.MarginBottom), modernTableAlignment: d.ModernTableAlignment, footnotes: d.Footnotes, pageFootnotes: map[int][]string{}, pageFootnoteMetrics: map[int]footnotePageMetrics{}, pageMetrics: map[int]footnotePageMetrics{}, finishedFootnotes: map[int]bool{}, totalPages: totalPages}

	r.pdf = fpdf.NewCustom(&fpdf.InitType{UnitStr: "pt", Size: fpdf.SizeType{Wd: w, Ht: h}})
	r.pdf.AliasNbPages("")
	r.pdf.SetAutoPageBreak(false, 0)
	r.pdf.SetMargins(0, 0, 0)
	for _, family := range []string{"LiberationSerif", "LiberationSans", "LiberationMono"} {
		for _, style := range []struct{ pdf, file string }{{"", "Regular"}, {"B", "Bold"}, {"I", "Italic"}, {"BI", "BoldItalic"}} {
			font, e := embeddedFonts.ReadFile("fonts/" + family + "-" + style.file + ".ttf")
			if e != nil {
				return nil, e
			}
			r.pdf.AddUTF8FontFromBytes(family, style.pdf, font)
		}
	}
	r.bookmarks = map[string]int{}
	r.header = d.Header
	r.footer = d.Footer
	r.headerDistance = twips(d.HeaderDistance)
	r.footerDistance = twips(d.FooterDistance)
	r.evenAndOddHeaders = d.EvenAndOddHeaders
	r.sectionStartPage = 1
	if len(d.Sections) > 0 {
		r.configurePageNumber(d.Sections[0], 1)
		r.setColumns(d.Sections[0])
		r.setRunningHeaders(d.Sections[0])
		r.header, r.footer = d.Header, d.Footer
	}
	r.newPage()
	return r, nil
}
func (r *documentRenderer) configurePageNumber(sec docSection, physicalPage int) {
	if sec.HasPageStart {
		r.pageNumberOffset = sec.PageStart - physicalPage
	}
	if sec.PageFormat != "" {
		r.pageNumberFormat = sec.PageFormat
	}
}
func (r *documentRenderer) displayedPageNumber(override string) string {
	if override == "" {
		override = r.pageNumberFormat
	}
	return formatNumber(r.pdf.PageNo()+r.pageNumberOffset, override)
}
func (r *documentRenderer) newPage() {
	r.finishColumns(r.y)
	r.finishFootnotes()
	r.pdf.AddPageFormat("P", fpdf.SizeType{Wd: r.pageWidth, Ht: r.pageHeight})
	r.pageMetrics[r.pdf.PageNo()] = footnotePageMetrics{r.pageWidth, r.pageHeight, r.left, r.right, r.top, r.bottom}
	r.y = r.top
	r.currentColumn, r.columnStart, r.columnLineTop, r.columnMax, r.columnHasContent = 0, r.top, math.Inf(1), r.top, false
	width := r.pageWidth - r.left - r.right
	header, footer := r.header, r.footer
	headerBlocks, footerBlocks := r.headerBlocks, r.footerBlocks
	if r.titlePage && r.pdf.PageNo() == r.sectionStartPage {
		header, footer = r.firstHeader, r.firstFooter
		headerBlocks, footerBlocks = r.firstHeaderBlocks, r.firstFooterBlocks
	} else if r.evenAndOddHeaders && (r.pdf.PageNo()+r.pageNumberOffset)%2 == 0 {
		header, footer = r.evenHeader, r.evenFooter
		headerBlocks, footerBlocks = r.evenHeaderBlocks, r.evenFooterBlocks
	}
	headerY := r.headerDistance
	if headerBlocks != nil {
		r.drawRunningBlocks(headerBlocks, r.left, headerY, width)
	} else {
		for _, p := range header {
			headerY = r.drawParagraph(p, r.left, headerY, width, false)
		}
	}
	footerHeight := 0.0
	if footerBlocks != nil {
		footerHeight = r.measureRunningBlocks(footerBlocks, width)
	} else {
		for _, p := range footer {
			footerHeight += twips(p.Before + p.After)
			for _, line := range r.lines(p, width) {
				footerHeight += line.height
			}
		}
	}
	footerY := r.pageHeight - r.footerDistance - footerHeight
	if footerBlocks != nil {
		r.drawRunningBlocks(footerBlocks, r.left, footerY, width)
	} else {
		for _, p := range footer {
			footerY = r.drawParagraph(p, r.left, footerY, width, false)
		}
	}
}
func (r *documentRenderer) measureRunningBlocks(blocks []docBlock, width float64) float64 {
	height := 0.0
	for _, block := range blocks {
		if p := block.Paragraph; p != nil {
			height += twips(p.Before+p.After) + paragraphBorderHeight(*p)
			for _, line := range r.lines(*p, width) {
				height += line.height
			}
		} else if block.Table != nil {
			height += r.measureNestedTable(block.Table)
		}
	}
	return height
}
func (r *documentRenderer) drawRunningBlocks(blocks []docBlock, x, y, width float64) float64 {
	for _, block := range blocks {
		if block.Paragraph != nil {
			y = r.drawParagraph(*block.Paragraph, x, y, width, false)
		} else if block.Table != nil {
			y = r.drawNestedTable(block.Table, x, y, width, math.Inf(-1), math.Inf(1))
		}
	}
	return y
}
func (r *documentRenderer) setRunningHeaders(sec docSection) {
	r.header, r.footer = sec.Header, sec.Footer
	r.firstHeader, r.firstFooter = sec.FirstHeader, sec.FirstFooter
	r.evenHeader, r.evenFooter = sec.EvenHeader, sec.EvenFooter
	r.headerBlocks, r.footerBlocks = sec.HeaderBlocks, sec.FooterBlocks
	r.firstHeaderBlocks, r.firstFooterBlocks = sec.FirstHeaderBlocks, sec.FirstFooterBlocks
	r.evenHeaderBlocks, r.evenFooterBlocks = sec.EvenHeaderBlocks, sec.EvenFooterBlocks
	r.titlePage = sec.TitlePage
}
func (r *documentRenderer) setColumns(sec docSection) {
	r.columnCount = sec.ColumnCount
	if r.columnCount < 1 {
		r.columnCount = 1
	}
	r.columnGap = twips(sec.ColumnGap)
	if r.columnGap < 0 {
		r.columnGap = 0
	}
	if r.pageWidth-r.left-r.right-float64(r.columnCount-1)*r.columnGap < float64(r.columnCount) {
		r.columnCount = 1
	}
	r.columnSeparator = sec.ColumnSeparator
	r.currentColumn, r.columnStart, r.columnLineTop, r.columnMax, r.columnHasContent = 0, r.y, math.Inf(1), r.y, false
}
func (r *documentRenderer) bodyWidth() float64 {
	count := r.columnCount
	if count < 1 {
		count = 1
	}
	return (r.pageWidth - r.left - r.right - float64(count-1)*r.columnGap) / float64(count)
}
func (r *documentRenderer) bodyX() float64 {
	return r.left + float64(r.currentColumn)*(r.bodyWidth()+r.columnGap)
}
func (r *documentRenderer) trackColumnContent(top, bottom float64) {
	if r.columnCount < 2 || bottom <= top {
		return
	}
	r.columnHasContent = true
	r.columnLineTop = math.Min(r.columnLineTop, top)
	r.columnMax = math.Max(r.columnMax, bottom)
}
func (r *documentRenderer) finishColumns(y float64) {
	if r.pdf == nil || r.pdf.PageNo() == 0 {
		return
	}
	if r.columnHasContent && r.columnCount > 1 && r.columnSeparator {
		r.pdf.SetDrawColor(0, 0, 0)
		r.pdf.SetLineWidth(0.5)
		for i := 1; i < r.columnCount; i++ {
			x := r.left + float64(i)*r.bodyWidth() + (float64(i)-0.5)*r.columnGap
			r.pdf.Line(x, r.columnLineTop, x, math.Min(r.columnMax, r.bodyBottom()))
		}
	}
	r.columnHasContent = false
}
func (r *documentRenderer) advanceFlow(y float64) {
	if r.currentColumn+1 < r.columnCount {
		r.currentColumn++
		r.y = r.columnStart
		return
	}
	r.newPage()
}
func (r *documentRenderer) setSection(sec docSection) {
	if sec.PageWidth > 0 {
		r.pageWidth = twips(sec.PageWidth)
	}
	if sec.PageHeight > 0 {
		r.pageHeight = twips(sec.PageHeight)
	}
	r.left, r.right, r.top, r.bottom = twips(sec.MarginLeft), twips(sec.MarginRight), twips(sec.MarginTop), twips(sec.MarginBottom)
	r.setRunningHeaders(sec)
	r.headerDistance, r.footerDistance = twips(sec.HeaderDistance), twips(sec.FooterDistance)
}
func (r *documentRenderer) measure(f fragment) float64 {
	r.setFont(f)
	return r.pdf.GetStringWidth(f.text) + float64(len([]rune(f.text)))*f.characterSpacing
}

func (r *documentRenderer) bodyBottom() float64 {
	return r.pageHeight - r.bottom - r.footnoteReserve[r.pdf.PageNo()]
}

func (r *documentRenderer) finishFootnotes() {
	page := r.pdf.PageNo()
	slices := r.footnotePlan[page]
	if page == 0 || len(slices) == 0 || r.finishedFootnotes[page] {
		return
	}
	r.finishedFootnotes[page] = true
	width := r.pageWidth - r.left - r.right
	height := 8.0
	for _, part := range slices {
		height += part.height
	}
	y := r.pageHeight - r.bottom - height
	r.pdf.SetLineWidth(0.5)
	r.pdf.Line(r.left, y+2, r.left+math.Min(144, width/3), y+2)
	y += 8
	for _, part := range slices {
		block := r.footnotes[part.id][part.block]
		if block.Paragraph != nil {
			r.drawParagraphRange(*block.Paragraph, r.left, y-part.offset, width, false, y, y+part.height)
		}
		if block.Table != nil {
			r.drawNestedTable(block.Table, r.left, y-part.offset, width, y, y+part.height)
		}
		y += part.height
	}
}

// Footnotes may break between paragraph lines and between table rows.
func (r *documentRenderer) footnoteSlices(id string, width float64) ([]footnoteSlice, error) {
	var result []footnoteSlice
	for index, block := range r.footnotes[id] {
		offset := 0.0
		if p := block.Paragraph; p != nil {
			lines := r.lines(*p, width)
			first, last := -1, -1
			for i, line := range lines {
				if !line.pageBreak && !line.columnBreak {
					if first < 0 {
						first = i
					}
					last = i
				}
			}
			for i, line := range lines {
				if line.pageBreak || line.columnBreak {
					result = append(result, footnoteSlice{id: id, block: index, offset: offset, width: width, pageBreak: true})
					continue
				}
				h := line.height
				if i == first {
					h += twips(p.Before) + paragraphBorderExtent(p.TopBorder)
				}
				if i == last {
					h += twips(p.After) + paragraphBorderExtent(p.BottomBorder)
				}
				if h > 0 {
					result = append(result, footnoteSlice{id: id, block: index, offset: offset, height: h, width: width})
					offset += h
				}
			}
		} else if block.Table != nil {
			var breakInCell bool
			walkTableParagraphs(block.Table, func(p *docParagraph) {
				breakInCell = breakInCell || p.PageBreakBefore
				for _, run := range p.Runs {
					breakInCell = breakInCell || run.PageBreak || run.ColumnBreak
				}
			})
			if breakInCell {
				return nil, fmt.Errorf("explicit page break inside a footnote table cell is not supported")
			}
			var intervals []lineInterval
			boundaries := []float64{0}
			for _, row := range r.planTableRows(block.Table, 0) {
				for _, cell := range row.cells {
					content, start := cell.contentAndOffset(row.height)
					r.collectCellIntervals(content, cell.contentWidth(content), offset+start, &intervals)
				}
				offset += row.height
				boundaries = append(boundaries, offset)
			}
			// A merged cell can have a line crossing a row boundary. Merge line
			// intervals across the table before deciding which breaks are safe.
			sort.Slice(intervals, func(i, j int) bool { return intervals[i].start < intervals[j].start })
			var merged []lineInterval
			for _, span := range intervals {
				span.start = math.Max(0, span.start)
				span.end = math.Min(offset, span.end)
				if span.end <= span.start {
					continue
				}
				if len(merged) > 0 && span.start < merged[len(merged)-1].end-0.0001 {
					merged[len(merged)-1].end = math.Max(merged[len(merged)-1].end, span.end)
				} else {
					merged = append(merged, span)
				}
			}
			for _, span := range merged {
				boundaries = append(boundaries, span.start, span.end)
			}
			sort.Float64s(boundaries)
			previous, active := 0.0, 0
			for _, end := range boundaries[1:] {
				if end <= previous+0.0001 {
					continue
				}
				for active < len(merged) && merged[active].end <= end+0.0001 {
					active++
				}
				if active < len(merged) && merged[active].start < end-0.0001 && merged[active].end > end+0.0001 {
					continue
				}
				result = append(result, footnoteSlice{id: id, block: index, offset: previous, height: end - previous, width: width})
				previous = end
			}
		}
	}
	return result, nil
}

func (r *documentRenderer) planFootnotes() (map[int][]footnoteSlice, map[int]float64, error) {
	plan := map[int][]footnoteSlice{}
	reserve := map[int]float64{}
	var pending []footnoteSlice
	lastBodyPage := r.bodyPageCount
	metrics := r.pageMetrics[1]
	for page := 1; page <= lastBodyPage || len(pending) > 0; page++ {
		if m, ok := r.pageMetrics[page]; ok {
			metrics = m
		}
		if m, ok := r.pageFootnoteMetrics[page]; ok {
			metrics = m
		}
		width := metrics.width - metrics.left - metrics.right
		for _, id := range r.pageFootnotes[page] {
			parts, err := r.footnoteSlices(id, width)
			if err != nil {
				return nil, nil, err
			}
			pending = append(pending, parts...)
		}
		if len(pending) == 0 {
			continue
		}
		available := metrics.height - metrics.top - metrics.bottom - 28 - 8
		used := 0.0
		for len(pending) > 0 {
			part := pending[0]
			if part.pageBreak {
				pending = pending[1:]
				break
			}
			if math.Abs(part.width-width) > 0.01 {
				return nil, nil, fmt.Errorf("footnote spanning pages of different widths is not supported")
			}
			if part.height > available+0.001 {
				return nil, nil, fmt.Errorf("footnote line or table row exceeds available page height")
			}
			if used+part.height > available+0.001 {
				break
			}
			parts := plan[page]
			if len(parts) > 0 && parts[len(parts)-1].id == part.id && parts[len(parts)-1].block == part.block && math.Abs(parts[len(parts)-1].offset+parts[len(parts)-1].height-part.offset) < 0.0001 {
				parts[len(parts)-1].height += part.height
				plan[page] = parts
			} else {
				plan[page] = append(parts, part)
			}
			used += part.height
			pending = pending[1:]
		}
		if used > 0 {
			reserve[page] = used + 8
		}
	}
	return plan, reserve, nil
}
func tokenize(s string) []string {
	var result []string
	var b strings.Builder
	space := false
	first := true
	for _, c := range s {
		isSpace := unicode.IsSpace(c) && c != '\n'
		if c == '\n' || c == '\t' {
			if b.Len() > 0 {
				result = append(result, b.String())
				b.Reset()
			}
			result = append(result, string(c))
			first = true
			continue
		}
		if !first && isSpace != space {
			result = append(result, b.String())
			b.Reset()
		}
		b.WriteRune(c)
		space = isSpace
		first = false
	}
	if b.Len() > 0 {
		result = append(result, b.String())
	}
	return result
}

type caseSegment struct {
	text  string
	small bool
}

func splitSmallCaps(text string, enabled bool) []caseSegment {
	if !enabled {
		return []caseSegment{{text: text}}
	}
	var out []caseSegment
	var b strings.Builder
	small := false
	first := true
	for _, ch := range text {
		next := unicode.IsLower(ch)
		if unicode.Is(unicode.Mn, ch) && !first {
			next = small
		}
		if !first && next != small {
			out = append(out, caseSegment{text: b.String(), small: small})
			b.Reset()
		}
		b.WriteRune(ch)
		small = next
		first = false
	}
	if b.Len() > 0 {
		out = append(out, caseSegment{text: b.String(), small: small})
	}
	return out
}
func (r *documentRenderer) lines(p docParagraph, width float64) []textLine {
	var lines []textLine
	line := textLine{}
	first := true
	available := func() float64 {
		w := width - twips(p.Left) - twips(p.Right)
		if first && p.NumberLabel == "" {
			w -= twips(p.FirstLine)
		}
		return math.Max(1, w)
	}
	tabWidth := func(following float64) float64 {
		position := twips(p.Left) + line.width
		if first && p.NumberLabel == "" {
			position += twips(p.FirstLine)
		}
		next := math.Inf(1)
		alignment := "left"
		for _, stop := range p.Tabs {
			v := twips(stop)
			if v > position+0.001 && v < next {
				next = v
				alignment = p.TabAlign[stop]
			}
		}
		if math.IsInf(next, 1) {
			next = (math.Floor(position/36) + 1) * 36
		}
		switch alignment {
		case "right", "end":
			next -= following
		case "center":
			next -= following / 2
		}
		return math.Max(0, next-position)
	}
	followingWidth := func(runIndex, offset int) float64 {
		var runs []docRun
		for i := runIndex; i < len(p.Runs); i++ {
			run := p.Runs[i]
			if i == runIndex {
				run.Text = run.Text[offset:]
			}
			if run.PageBreak || run.ColumnBreak {
				break
			}
			end := strings.IndexAny(run.Text, "\t\n")
			if end >= 0 {
				run.Text = run.Text[:end]
			}
			runs = append(runs, run)
			if end >= 0 {
				break
			}
		}
		measured := r.lines(docParagraph{Runs: runs}, 1000000)
		if len(measured) == 0 {
			return 0
		}
		return measured[0].width
	}

	flush := func() {
		for len(line.parts) > 0 && len(line.parts[len(line.parts)-1].image) == 0 && !line.parts[len(line.parts)-1].tab && line.parts[len(line.parts)-1].bookmark == "" && strings.TrimSpace(line.parts[len(line.parts)-1].text) == "" {
			line.width -= line.parts[len(line.parts)-1].width
			line.parts = line.parts[:len(line.parts)-1]
		}
		if line.height == 0 {
			size := float64(p.DefaultSize) / 2
			if size == 0 {
				size = 13
			}
			line.height = size * 1.15
		}
		natural := line.height
		if p.Line > 0 {
			switch p.LineRule {
			case "exact":
				line.height = twips(p.Line)
			case "atLeast":
				line.height = math.Max(natural, twips(p.Line))
			case "auto", "":
				line.height = natural * float64(p.Line) / 240
			}
		}
		line.baseline = natural*0.8 + (line.height-natural)*0.5
		lines = append(lines, line)
		line = textLine{}
		first = false
	}
	for runIndex, run := range p.Runs {
		if run.Bookmark != "" {
			line.parts = append(line.parts, fragment{bookmark: run.Bookmark})
			continue
		}
		if run.PageNumber {
			run.Text = r.displayedPageNumber(run.FieldFormat)
		}
		if run.TotalPages {
			r.totalPagesUsed = true
			if r.totalPages > 0 {
				run.Text = formatNumber(r.totalPages, run.FieldFormat)
			} else {
				run.Text = "{nb}"
			}
		}
		if run.PageBreak || run.ColumnBreak {
			if len(line.parts) > 0 {
				flush()
			}
			lines = append(lines, textLine{pageBreak: run.PageBreak, columnBreak: run.ColumnBreak})
			continue
		}
		if run.ImageID != "" {
			if run.Anchor != nil && run.Anchor.Wrap == "none" {
				continue
			}
			if len(run.ImageData) == 0 || run.ImageType == "" {
				continue
			}
			w, h := run.ImageWidth, run.ImageHeight
			if w <= 0 || h <= 0 {
				continue
			}
			layoutWidth, layoutHeight := rotatedImageBounds(w, h, run.ImageRotation)
			if layoutWidth > available() {
				scale := available() / layoutWidth
				w, h = w*scale, h*scale
				layoutWidth, layoutHeight = rotatedImageBounds(w, h, run.ImageRotation)
			}
			if line.width > 0 && line.width+layoutWidth > available() {
				flush()
			}
			line.parts = append(line.parts, fragment{width: layoutWidth, imageWidth: w, image: run.ImageData, imageType: run.ImageType, imageHeight: h, imageLayoutHeight: layoutHeight, imageCrop: run.ImageCrop, imageFlip: run.ImageFlip, imageRotation: run.ImageRotation, imageStroke: run.ImageStroke, link: run.Link})
			line.width += layoutWidth
			line.height = math.Max(line.height, layoutHeight)
			continue
		}
		style := ""
		if run.Bold {
			style += "B"
		}
		if run.Italic {
			style += "I"
		}
		size := float64(run.Size) / 2
		if size == 0 {
			size = 13
		}
		fontSize, baselineShift := size, 0.0
		switch run.Vertical {
		case "superscript":
			fontSize = size * 0.65
			baselineShift = -size * 0.35
		case "subscript":
			fontSize = size * 0.65
			baselineShift = size * 0.18
		}
		textOffset := 0
		for _, segment := range splitEmoji(run.Text) {
			if segment.emoji {
				textOffset += len(segment.text)
				glyph, err := emojiImage(segment.text)
				if err != nil {
					r.pdf.SetError(err)
					continue
				}
				w, h, advance := glyph.width*fontSize, glyph.height*fontSize, glyph.advance*fontSize
				if line.width > 0 && line.width+advance > available() {
					flush()
				}
				line.parts = append(line.parts, fragment{image: glyph.png, imageType: "PNG", imageWidth: w, imageHeight: h, width: advance, actualText: segment.text, size: fontSize, baselineShift: baselineShift, link: run.Link})
				line.width += advance
				line.height = math.Max(line.height, math.Max(size*1.15, h))
				continue
			}
			for _, casePart := range splitSmallCaps(segment.text, run.SmallCaps && !run.Caps) {
				for _, token := range tokenize(casePart.text) {
					textOffset += len(token)
					if token == "\n" {
						flush()
						continue
					}
					f := fragment{text: token, family: fontFamily(run.Font), style: style, size: fontSize, link: run.Link, underline: run.Underline || run.Link != "", color: run.Color, strike: run.Strike, highlight: run.Highlight, baselineShift: baselineShift, characterSpacing: twips(run.CharacterSpacing), footnoteID: run.FootnoteID, pageNumber: run.PageNumber, pageNumberFormat: run.FieldFormat}
					if run.Caps || casePart.small {
						f.text = strings.ToUpper(token)
						if f.text != token {
							f.actualText = token
						}
						if casePart.small {
							f.size *= 0.8
						}
					}
					if token == "\t" {
						f.tab = true
						f.width = tabWidth(followingWidth(runIndex, textOffset))
					} else {
						f.width = r.measure(f)
					}
					if line.width > 0 && line.width+f.width > available() && (strings.TrimSpace(token) != "" || f.tab) {
						flush()
						if f.tab {
							f.width = tabWidth(followingWidth(runIndex, textOffset))
						}
					}

					if len(line.parts) == 0 && !f.tab && strings.TrimSpace(token) == "" {
						continue
					}
					if !f.tab && !f.pageNumber && f.width > available() && strings.TrimSpace(token) != "" {
						graphemes := uniseg.NewGraphemes(token)
						var source, visible strings.Builder
						chunkWidth := 0.0
						emit := func() {
							if source.Len() == 0 {
								return
							}
							part := f
							part.text = visible.String()
							part.width = chunkWidth
							part.actualText = ""
							if part.text != source.String() {
								part.actualText = source.String()
							}
							line.parts = append(line.parts, part)
							line.width += part.width
							line.height = math.Max(line.height, size*1.15)
							source.Reset()
							visible.Reset()
							chunkWidth = 0
						}
						for graphemes.Next() {
							original := graphemes.Str()
							shown := original
							if run.Caps || casePart.small {
								shown = strings.ToUpper(original)
							}
							piece := f
							piece.text = shown
							w := r.measure(piece)
							if chunkWidth > 0 && chunkWidth+w > available() {
								emit()
								flush()
							}
							source.WriteString(original)
							visible.WriteString(shown)
							chunkWidth += w
						}
						emit()
						continue
					}
					line.parts = append(line.parts, f)
					line.width += f.width
					line.height = math.Max(line.height, size*1.15)
				}
			}
		}
	}
	if len(line.parts) > 0 || len(lines) == 0 {
		flush()
	}
	return lines
}
func justificationExtra(line textLine, available float64, enabled bool) float64 {
	if !enabled || available <= line.width {
		return 0
	}
	spaces := 0
	for _, part := range line.parts {
		if len(part.image) == 0 && !part.tab && strings.TrimSpace(part.text) == "" {
			spaces += len([]rune(part.text))
		}
	}
	if spaces == 0 {
		return 0
	}
	return (available - line.width) / float64(spaces)
}
func highlightColor(name string) (int, int, int, bool) {
	colors := map[string][3]int{"yellow": {255, 255, 0}, "green": {0, 255, 0}, "cyan": {0, 255, 255}, "magenta": {255, 0, 255}, "blue": {0, 0, 255}, "red": {255, 0, 0}, "darkblue": {0, 0, 128}, "darkcyan": {0, 128, 128}, "darkgreen": {0, 128, 0}, "darkmagenta": {128, 0, 128}, "darkred": {128, 0, 0}, "darkyellow": {128, 128, 0}, "darkgray": {128, 128, 128}, "lightgray": {192, 192, 192}, "black": {0, 0, 0}, "white": {255, 255, 255}}
	c, ok := colors[strings.ToLower(name)]
	return c[0], c[1], c[2], ok
}

type floatingImage struct {
	page                            int
	pageHeight, x, y, width, height float64
	data                            []byte
	imageType                       string
	crop                            [4]int
	flip                            [2]bool
	rotation                        float64
	stroke                          *imageStroke
}

func (r *documentRenderer) drawImage(name string, opts fpdf.ImageOptions, x, y, width, height float64, crop [4]int, flip [2]bool, rotation float64, stroke *imageStroke) {
	if flip[0] {
		crop[0], crop[2] = crop[2], crop[0]
	}
	if flip[0] || flip[1] || rotation != 0 {
		xScale, yScale := 100.0, 100.0
		if flip[0] {
			xScale = -100
		}
		if flip[1] {
			yScale = -100
		}
		r.pdf.TransformBegin()
		if rotation != 0 {
			r.pdf.TransformRotate(-rotation, x+width/2, y+height/2)
		}
		r.pdf.TransformScale(xScale, yScale, x+width/2, y+height/2)
		defer r.pdf.TransformEnd()
	}
	horizontal := 1 - float64(crop[0])/100000 - float64(crop[2])/100000
	vertical := 1 - float64(crop[1])/100000 - float64(crop[3])/100000
	if crop == [4]int{} || horizontal <= 0 || vertical <= 0 {
		r.pdf.ImageOptions(name, x, y, width, height, false, opts, 0, "")
	} else {
		r.pdf.ClipRect(x, y, width, height, false)
		fullWidth, fullHeight := width/horizontal, height/vertical
		r.pdf.ImageOptions(name, x-float64(crop[0])/100000*fullWidth, y-float64(crop[1])/100000*fullHeight, fullWidth, fullHeight, false, opts, 0, "")
		r.pdf.ClipEnd()
	}
	if stroke != nil {
		value := vmlColor(stroke.Color, 0)
		r.pdf.SetDrawColor(int(value>>16), int(value>>8&255), int(value&255))
		r.pdf.SetLineWidth(stroke.Width)
		r.pdf.Rect(x, y, width, height, "D")
		r.pdf.SetDrawColor(0, 0, 0)
	}
}

func (r *documentRenderer) drawFloating(img floatingImage) {
	name := fmt.Sprintf("image-%x", sha256.Sum256(img.data))
	opts := fpdf.ImageOptions{ImageType: img.imageType, ReadDpi: true}
	r.pdf.RegisterImageOptionsReader(name, opts, bytes.NewReader(img.data))
	// SetPage does not change FPDF's current page-height state; compensate when
	// appending a foreground object to a page of another size.
	adjustedY := img.y + r.pageHeight - img.pageHeight
	r.drawImage(name, opts, img.x, adjustedY, img.width, img.height, img.crop, img.flip, img.rotation, img.stroke)
}
func (r *documentRenderer) placeFloating(run docRun, paragraphX, paragraphY, paragraphWidth, lineHeight float64) {
	a := run.Anchor
	x, xWidth := paragraphX, paragraphWidth
	y, yHeight := paragraphY, lineHeight
	switch a.RelativeH {
	case "page":
		x = 0
		xWidth = r.pageWidth
	case "margin":
		x = r.left
		xWidth = r.pageWidth - r.left - r.right
	case "leftMargin":
		x = 0
		xWidth = r.left
	case "rightMargin":
		x = r.pageWidth - r.right
		xWidth = r.right
	}
	switch a.RelativeV {
	case "page":
		y = 0
		yHeight = r.pageHeight
	case "margin":
		y = r.top
		yHeight = r.pageHeight - r.top - r.bottom
	case "topMargin":
		y = 0
		yHeight = r.top
	case "bottomMargin":
		y = r.pageHeight - r.bottom
		yHeight = r.bottom
	}
	switch a.AlignH {
	case "center":
		x += (xWidth - run.ImageWidth) / 2
	case "right", "outside":
		x += xWidth - run.ImageWidth
	case "left", "inside":
	default:
		x += a.OffsetX
	}
	switch a.AlignV {
	case "center":
		y += (yHeight - run.ImageHeight) / 2
	case "bottom", "outside":
		y += yHeight - run.ImageHeight
	case "top", "inside":
	default:
		y += a.OffsetY
	}
	img := floatingImage{page: r.pdf.PageNo(), pageHeight: r.pageHeight, x: x, y: y, width: run.ImageWidth, height: run.ImageHeight, data: run.ImageData, imageType: run.ImageType, crop: run.ImageCrop, flip: run.ImageFlip, rotation: run.ImageRotation, stroke: run.ImageStroke}
	r.addLink(run.Link, x, y, run.ImageWidth, run.ImageHeight)
	if a.Behind {
		r.drawFloating(img)
	} else {
		r.foreground = append(r.foreground, img)
	}
}
func (r *documentRenderer) flushForeground() {
	last := r.pdf.PageNo()
	for _, img := range r.foreground {
		r.pdf.SetPage(img.page)
		r.drawFloating(img)
	}
	r.pdf.SetPage(last)
}
func (r *documentRenderer) addLink(link string, x, y, width, height float64) {
	if link == "" {
		return
	}
	if strings.HasPrefix(link, "#") {
		r.bookmarkLinks = append(r.bookmarkLinks, bookmarkLink{strings.TrimPrefix(link, "#"), r.pdf.PageNo(), x, y, width, height, r.pageHeight})
	} else {
		r.pdf.LinkString(x, y, width, height, link)
	}
}
func (r *documentRenderer) drawParagraph(p docParagraph, x, y, width float64, breakPages bool) float64 {
	return r.drawParagraphRange(p, x, y, width, breakPages, math.Inf(-1), math.Inf(1))
}
func (r *documentRenderer) drawShapeOutline(kind string, sx, sy, w, h float64, style string) {
	switch kind {
	case "rect":
		r.pdf.Rect(sx, sy, w, h, style)
	case "roundTop":
		r.pdf.RoundedRect(sx, sy, w, h, math.Min(w, h)*0.167, "12", style)
	case "smiley":
		r.pdf.Ellipse(sx+w/2, sy+h/2, w/2, h/2, 0, style)
	case "triangle":
		r.pdf.Polygon([]fpdf.PointType{{X: sx + w/2, Y: sy}, {X: sx + w, Y: sy + h}, {X: sx, Y: sy + h}}, style)
	case "diamond":
		r.pdf.Polygon([]fpdf.PointType{{X: sx + w/2, Y: sy}, {X: sx + w, Y: sy + h/2}, {X: sx + w/2, Y: sy + h}, {X: sx, Y: sy + h/2}}, style)
	case "arrow":
		r.pdf.Polygon([]fpdf.PointType{{X: sx, Y: sy + h/4}, {X: sx + w*0.65, Y: sy + h/4}, {X: sx + w*0.65, Y: sy}, {X: sx + w, Y: sy + h/2}, {X: sx + w*0.65, Y: sy + h}, {X: sx + w*0.65, Y: sy + h*0.75}, {X: sx, Y: sy + h*0.75}}, style)
	}
}
func vmlColor(s string, fallback uint64) uint64 {
	color := strings.ToLower(strings.TrimPrefix(strings.Split(strings.TrimSpace(s), " ")[0], "#"))
	if value, err := strconv.ParseUint(color, 16, 24); err == nil && len(color) == 6 {
		return value
	}
	if named, ok := colornames.Map[color]; ok {
		return uint64(named.R)<<16 | uint64(named.G)<<8 | uint64(named.B)
	}
	return fallback
}
func vmlDashPattern(style string, width float64, cap string) []float64 {
	var units []float64
	dot := 0.1
	if strings.EqualFold(cap, "round") {
		dot = 0
	}
	switch strings.ToLower(strings.TrimSpace(style)) {
	case "shortdash":
		units = []float64{2, 2}
	case "shortdot":
		units = []float64{dot, 2}
	case "shortdashdot":
		units = []float64{2, 2, dot, 2}
	case "shortdashdotdot":
		units = []float64{2, 2, dot, 2, dot, 2}
	case "dot":
		units = []float64{1, 2}
	case "dash":
		units = []float64{4, 2}
	case "longdash":
		units = []float64{8, 2}
	case "dashdot":
		units = []float64{4, 2, 1, 2}
	case "longdashdot":
		units = []float64{8, 2, 1, 2}
	case "longdashdotdot":
		units = []float64{8, 2, 1, 2, 1, 2}
	case "", "solid":
		return nil
	default:
		fields := strings.Fields(style)
		if len(fields) < 2 || len(fields)%2 != 0 {
			return nil
		}
		for _, field := range fields {
			value, err := strconv.ParseFloat(field, 64)
			if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > 10000 {
				return nil
			}
			units = append(units, value)
		}
	}
	positive := false
	for i, value := range units {
		units[i] = value * width
		positive = positive || value > 0
	}
	if !positive {
		return nil
	}
	return units
}
func (r *documentRenderer) drawParagraphRange(p docParagraph, x, y, width float64, breakPages bool, clipTop, clipBottom float64) float64 {
	if p.PageBreakBefore && breakPages {
		r.newPage()
		y = r.y
		x = r.bodyX()
	}
	y += twips(p.Before)
	drawShapes := func(anchorY float64) {
		for _, shape := range p.Shapes {
			if anchorY+shape.Top < clipTop || anchorY+shape.Top >= clipBottom {
				continue
			}
			if shape.Kind != "" && shape.Kind != "line" {
				if shape.NoStroke && shape.NoFill {
					continue
				}
				sx, sy, w, h := x+shape.Left, anchorY+shape.Top, shape.Width, shape.Height
				if shadow := shape.Shadow; shadow != nil && shadow.Opacity > 0 {
					value := vmlColor(shadow.Color, 0)
					r.pdf.SetFillColor(int(value>>16), int(value>>8&255), int(value&255))
					r.pdf.SetDrawColor(int(value>>16), int(value>>8&255), int(value&255))
					r.pdf.SetAlpha(shadow.Opacity, "Normal")
					shadowStyle := "F"
					if shape.NoFill {
						shadowStyle = "D"
						lineWidth := shape.StrokeWidth
						if lineWidth <= 0 {
							lineWidth = 0.75
						}
						r.pdf.SetLineWidth(lineWidth)
					}
					r.drawShapeOutline(shape.Kind, sx+shadow.OffsetX, sy+shadow.OffsetY, w, h, shadowStyle)
					r.pdf.SetAlpha(1, "Normal")
				}
				value := vmlColor(shape.Fill, 0xffffff)
				r.pdf.SetFillColor(int(value>>16), int(value>>8&255), int(value&255))
				value = vmlColor(shape.Stroke, 0)
				r.pdf.SetDrawColor(int(value>>16), int(value>>8&255), int(value&255))
				strokeWidth := shape.StrokeWidth
				if strokeWidth <= 0 {
					strokeWidth = 0.75
				}
				r.pdf.SetLineWidth(strokeWidth)
				cap := strings.ToLower(shape.EndCap)
				if cap == "round" || cap == "square" {
					r.pdf.SetLineCapStyle(cap)
				}
				pattern := vmlDashPattern(shape.DashStyle, strokeWidth, cap)
				if len(pattern) > 0 && !shape.NoStroke {
					r.pdf.SetDashPattern(pattern, 0)
				}
				style := "FD"
				if shape.NoStroke {
					style = "F"
				} else if shape.NoFill {
					style = "D"
				}
				r.drawShapeOutline(shape.Kind, sx, sy, w, h, style)
				if len(pattern) > 0 && !shape.NoStroke {
					r.pdf.SetDashPattern(nil, 0)
				}
				if cap == "round" || cap == "square" {
					r.pdf.SetLineCapStyle("butt")
				}
				if shape.Kind == "smiley" {
					r.pdf.Ellipse(sx+w*0.34, sy+h*0.36, w*0.05, h*0.055, 0, "D")
					r.pdf.Ellipse(sx+w*0.66, sy+h*0.36, w*0.05, h*0.055, 0, "D")
					r.pdf.Curve(sx+w*0.22, sy+h*0.68, sx+w*0.50, sy+h*0.93, sx+w*0.78, sy+h*0.68, "D")
				}
				continue
			}
			if shape.NoStroke {
				continue
			}
			value := vmlColor(shape.Stroke, 0)
			r.pdf.SetDrawColor(int(value>>16), int(value>>8&255), int(value&255))
			lineWidth := shape.StrokeWidth
			if lineWidth <= 0 {
				lineWidth = 0.5
			}
			r.pdf.SetLineWidth(lineWidth)
			cap := strings.ToLower(shape.EndCap)
			if cap == "round" || cap == "square" {
				r.pdf.SetLineCapStyle(cap)
			}
			pattern := vmlDashPattern(shape.DashStyle, lineWidth, cap)
			if len(pattern) > 0 {
				r.pdf.SetDashPattern(pattern, 0)
			}
			r.pdf.Line(x+shape.Left, anchorY+shape.Top, x+shape.Left+shape.Width, anchorY+shape.Top+shape.Height)
			if len(pattern) > 0 {
				r.pdf.SetDashPattern(nil, 0)
			}
			if cap == "round" || cap == "square" {
				r.pdf.SetLineCapStyle("butt")
			}
			r.pdf.SetDrawColor(0, 0, 0)
		}
	}
	lines := r.lines(p, width)
	if p.KeepLines && breakPages {
		total := 0.0
		explicitBreak := false
		for _, line := range lines {
			total += line.height
			if line.pageBreak || line.columnBreak {
				explicitBreak = true
			}
		}
		usable := r.bodyBottom() - r.top
		if !explicitBreak && total <= usable && y+total > r.bodyBottom() && y > r.top {
			r.advanceFlow(y)
			y = r.y
			x = r.bodyX()
		}
	}
	topHeight := paragraphBorderExtent(p.TopBorder)
	if breakPages && topHeight > 0 && len(lines) > 0 && y+topHeight+lines[0].height > r.bodyBottom() && y > r.top {
		r.advanceFlow(y)
		y = r.y
		x = r.bodyX()
	}
	leftEdge, rightEdge := x+twips(p.Left), x+width-twips(p.Right)
	if p.LeftBorder.Enabled {
		leftEdge -= float64(p.LeftBorder.Space)
	}
	if p.RightBorder.Enabled {
		rightEdge += float64(p.RightBorder.Space)
	}
	sideStart := y
	drawSides := func(end float64) {
		top, bottom := math.Max(sideStart, clipTop), math.Min(end, clipBottom)
		if bottom <= top {
			return
		}
		if p.LeftBorder.Enabled {
			r.drawBorder(p.LeftBorder, leftEdge, top, leftEdge, bottom, 1.5)
		}
		if p.RightBorder.Enabled {
			r.drawBorder(p.RightBorder, rightEdge, top, rightEdge, bottom, 1.5)
		}
	}
	if p.TopBorder.Enabled && y >= clipTop && y < clipBottom {
		r.drawBorder(p.TopBorder, leftEdge, y, rightEdge, y, 1.5)
	}
	y += topHeight
	for i, line := range lines {
		if line.pageBreak || line.columnBreak {
			if i == 0 {
				drawShapes(y - topHeight)
			}
			if breakPages {
				drawSides(y)
				oldX := x
				if line.columnBreak {
					r.advanceFlow(y)
				} else {
					r.newPage()
				}
				y = r.y
				x = r.bodyX()
				leftEdge, rightEdge = leftEdge+x-oldX, rightEdge+x-oldX
				sideStart = y
			}
			continue
		}
		if breakPages && y+line.height > r.bodyBottom() {
			drawSides(y)
			oldX := x
			r.advanceFlow(y)
			y = r.y
			x = r.bodyX()
			leftEdge, rightEdge = leftEdge+x-oldX, rightEdge+x-oldX
			sideStart = y
		}
		if i == 0 {
			drawShapes(y - topHeight)
		}
		if y < clipTop-0.0001 || y >= clipBottom-0.0001 {
			y += line.height
			continue
		}
		if breakPages && len(line.parts) > 0 {
			r.trackColumnContent(y, y+line.height)
		}
		for index := range line.parts {
			part := &line.parts[index]
			if part.pageNumber {
				oldWidth := part.width
				part.text = r.displayedPageNumber(part.pageNumberFormat)
				part.width = r.measure(*part)
				line.width += part.width - oldWidth
			}
		}
		if len(p.Fill) == 6 {
			if color, err := strconv.ParseUint(p.Fill, 16, 24); err == nil {
				top, bottom := math.Max(y, clipTop), math.Min(y+line.height, clipBottom)
				if bottom > top {
					r.pdf.SetFillColor(int(color>>16), int(color>>8&255), int(color&255))
					r.pdf.Rect(x+twips(p.Left), top, math.Max(0, width-twips(p.Left+p.Right)), bottom-top, "F")
				}
			}
		}
		if i == 0 {
			for _, run := range p.Runs {
				if run.Anchor != nil && run.Anchor.Wrap == "none" && len(run.ImageData) > 0 {
					r.placeFloating(run, x, y, width, line.height)
				}
			}
		}
		left := x + twips(p.Left)
		available := width - twips(p.Left) - twips(p.Right)
		if i == 0 && p.NumberLabel == "" {
			left += twips(p.FirstLine)
			available -= twips(p.FirstLine)
		}
		if i == 0 && p.NumberLabel != "" {
			marker := fragment{family: "LiberationSerif", size: 13}
			if len(p.Runs) > 0 {
				run := p.Runs[0]
				marker.family = fontFamily(run.Font)
				if run.Size > 0 {
					marker.size = float64(run.Size) / 2
				}
				if run.Bold {
					marker.style += "B"
				}
				if run.Italic {
					marker.style += "I"
				}
			}
			hasEmoji := false
			for _, segment := range splitEmoji(p.NumberLabel) {
				if segment.emoji {
					hasEmoji = true
					break
				}
			}
			if hasEmoji {
				run := docRun{Text: p.NumberLabel, Font: marker.family, Size: int(marker.size * 2), Bold: strings.Contains(marker.style, "B"), Italic: strings.Contains(marker.style, "I")}
				r.drawParagraphRange(docParagraph{Runs: []docRun{run}}, x+twips(p.Left+p.FirstLine), y, math.Max(100, twips(-p.FirstLine)), false, clipTop, clipBottom)
			} else {
				r.setFont(marker)
				r.pdf.SetTextColor(0, 0, 0)
				r.pdf.Text(x+twips(p.Left+p.FirstLine), y+line.baseline, p.NumberLabel)
			}
		}
		switch p.Align {
		case "center":
			left += (available - line.width) / 2
		case "right":
			left += available - line.width
		}
		extra := justificationExtra(line, available, (p.Align == "both" || p.Align == "distribute") && i < len(lines)-1)
		for _, part := range line.parts {
			if part.footnoteID != "" && !r.repeatingTableHeader {
				page := r.pdf.PageNo()
				ids := r.pageFootnotes[page]
				seen := false
				for _, id := range ids {
					if id == part.footnoteID {
						seen = true
						break
					}
				}
				if !seen {
					r.pageFootnotes[page] = append(ids, part.footnoteID)
					r.pageFootnoteMetrics[page] = footnotePageMetrics{r.pageWidth, r.pageHeight, r.left, r.right, r.top, r.bottom}
				}
			}
			if part.bookmark != "" {
				if _, ok := r.bookmarks[part.bookmark]; !ok {
					id := r.pdf.AddLink()
					r.bookmarks[part.bookmark] = id
					r.pdf.SetLink(id, y, r.pdf.PageNo())
				}
				continue
			}
			if part.tab {
				left += part.width
				continue
			}
			if len(part.image) > 0 {
				name := fmt.Sprintf("image-%x", sha256.Sum256(part.image))
				opts := fpdf.ImageOptions{ImageType: part.imageType, ReadDpi: true}
				r.pdf.RegisterImageOptionsReader(name, opts, bytes.NewReader(part.image))
				imageWidth := part.width
				if part.imageWidth > 0 {
					imageWidth = part.imageWidth
				}
				if part.actualText != "" {
					r.pdf.RawWriteStr("/Span <</ActualText <" + actualTextHex(part.actualText) + ">>> BDC\n")
					r.setFont(fragment{family: "LiberationSerif", size: part.size})
					r.pdf.Text(left, y+line.baseline, "\u200b")
				}
				layoutHeight := part.imageLayoutHeight
				if layoutHeight <= 0 {
					layoutHeight = part.imageHeight
				}
				imageX := left
				if part.imageRotation != 0 {
					imageX += (part.width - imageWidth) / 2
				}
				imageY := y + line.height - (layoutHeight+part.imageHeight)/2 + part.baselineShift
				r.drawImage(name, opts, imageX, imageY, imageWidth, part.imageHeight, part.imageCrop, part.imageFlip, part.imageRotation, part.imageStroke)
				linkWidth := imageWidth
				if part.imageRotation != 0 {
					linkWidth = part.width
				}
				r.addLink(part.link, left, y+line.height-layoutHeight+part.baselineShift, linkWidth, layoutHeight)
				if part.actualText != "" {
					r.pdf.RawWriteStr("EMC\n")
				}
				left += part.width
				continue
			}
			r.setFont(part)
			red, green, blue := 0, 0, 0
			if len(part.color) == 6 {
				if color, err := strconv.ParseUint(part.color, 16, 24); err == nil {
					red = int(color >> 16)
					green = int(color >> 8 & 255)
					blue = int(color & 255)
				}
			} else if part.link != "" {
				blue = 255
			}
			r.pdf.SetTextColor(red, green, blue)
			baseline := y + line.baseline + part.baselineShift
			if red, green, blue, ok := highlightColor(part.highlight); ok {
				r.pdf.SetFillColor(red, green, blue)
				r.pdf.Rect(left, y, part.width, line.height, "F")
			}
			if part.actualText != "" {
				r.pdf.RawWriteStr("/Span <</ActualText <" + actualTextHex(part.actualText) + ">>> BDC\n")
			}
			if part.characterSpacing != 0 {
				r.pdf.RawWriteStr(fmt.Sprintf("BT %.4f Tc ET\n", part.characterSpacing))
			}
			r.pdf.Text(left, baseline, part.text)
			if part.characterSpacing != 0 {
				r.pdf.RawWriteStr("BT 0 Tc ET\n")
			}
			if part.actualText != "" {
				r.pdf.RawWriteStr("EMC\n")
			}
			if part.underline {
				r.pdf.SetDrawColor(red, green, blue)
				r.pdf.SetLineWidth(0.5)
				r.pdf.Line(left, baseline+1, left+part.width, baseline+1)
				r.pdf.SetDrawColor(0, 0, 0)
			}
			if part.strike {
				r.pdf.SetDrawColor(red, green, blue)
				r.pdf.SetLineWidth(0.5)
				r.pdf.Line(left, baseline-part.size*0.3, left+part.width, baseline-part.size*0.3)
				r.pdf.SetDrawColor(0, 0, 0)
			}
			r.addLink(part.link, left, y, part.width, line.height)
			left += part.width
			if extra > 0 && strings.TrimSpace(part.text) == "" {
				left += extra * float64(len([]rune(part.text)))
			}
		}
		y += line.height
	}
	if p.BottomBorder.Enabled {
		border := p.BottomBorder
		lineY := y + float64(border.Space)
		borderWidth := float64(border.Size) / 8
		if borderWidth <= 0 {
			borderWidth = 0.5
		}
		if lineY >= clipTop && lineY < clipBottom {
			r.drawBorder(border, leftEdge, lineY, rightEdge, lineY, 1.5)
		}
		if border.Style == "double" {
			borderWidth *= 3
		}
		y += float64(border.Space) + borderWidth
	}
	drawSides(y)
	return y + twips(p.After)
}
func paragraphBorderHeight(p docParagraph) float64 {
	return paragraphBorderExtent(p.TopBorder) + paragraphBorderExtent(p.BottomBorder)
}
func paragraphBorderExtent(border docBorder) float64 {
	if !border.Enabled {
		return 0
	}
	width := float64(border.Size) / 8
	if width <= 0 {
		width = 0.5
	}
	if border.Style == "double" {
		width *= 3
	}
	return float64(border.Space) + width
}

type tableCellPlacement struct {
	cell        docCell
	x, w, h     float64
	column      int
	first, last bool
	merge       *verticalMerge
	mergeOffset float64
}
type verticalMerge struct {
	cell                  docCell
	height, contentHeight float64
	refs                  []*tableCellPlacement
}
type tableRowPlan struct {
	cells             []tableCellPlacement
	height            float64
	exact             bool
	index, total      int
	previous          []tableCellPlacement
	tableHasOverrides bool
}
type lineInterval struct{ start, end float64 }

func resolvedCellMargins(cell *docCell) cellMargins {
	if cell.Margins != nil {
		return *cell.Margins
	}
	return cellMargins{left: 108, right: 108}
}
func tableLeftMargin(t *docTable) float64 {
	if t.Margins != nil {
		return twips(t.Margins.left)
	}
	return 5.4
}
func (r *documentRenderer) tableX(t *docTable, x, available float64) float64 {
	width := 0.0
	for _, w := range t.Grid {
		width += twips(w)
	}
	if width <= 0 {
		for _, row := range t.Rows {
			rowWidth := 0.0
			for _, cell := range row.Cells {
				rowWidth += twips(cell.Width)
			}
			width = math.Max(width, rowWidth)
		}
	}
	switch t.Align {
	case "center":
		return x + (available-width)/2
	case "right", "end":
		return x + available - width
	default:
		x += twips(t.Indent)
		if !r.modernTableAlignment {
			x -= tableLeftMargin(t)
		}
		return x
	}
}
func (p *tableCellPlacement) contentWidth(cell *docCell) float64 {
	m := resolvedCellMargins(cell)
	return math.Max(p.w-twips(m.left+m.right), 1)
}

func (r *documentRenderer) measureCellContent(cell *docCell, width float64) float64 {
	var height float64
	for _, block := range cellContent(cell) {
		if p := block.Paragraph; p != nil {
			height += twips(p.Before) + twips(p.After) + paragraphBorderHeight(*p)
			for _, line := range r.lines(*p, width) {
				height += line.height
			}
		} else if block.Table != nil {
			height += r.measureNestedTable(block.Table)
		}
	}
	return height
}
func (r *documentRenderer) tableRowLayout(t *docTable, row *docRow, x float64) ([]tableCellPlacement, float64) {
	grid := row.Before
	for i := 0; i < grid && i < len(t.Grid); i++ {
		x += twips(t.Grid[i])
	}
	var cells []tableCellPlacement
	var height float64
	for _, cell := range row.Cells {
		w := 0.0
		for i := 0; i < cell.Span && grid+i < len(t.Grid); i++ {
			w += twips(t.Grid[grid+i])
		}
		if w <= 0 {
			w = twips(cell.Width)
		}
		m := resolvedCellMargins(&cell)
		h := r.measureCellContent(&cell, math.Max(w-twips(m.left+m.right), 1)) + twips(m.top+m.bottom)
		cells = append(cells, tableCellPlacement{cell: cell, x: x, w: w, h: h, column: grid})
		height = math.Max(height, h)
		x += w
		grid += cell.Span
	}
	for i := range t.Rows {
		if row == &t.Rows[i] {
			height += tableRowBorderAllowance(t, i)
			break
		}
	}
	if row.Height > 0 {
		switch row.HeightRule {
		case "exact":
			height = twips(row.Height)
		case "atLeast", "":
			height = math.Max(height, twips(row.Height))
		}
	}
	if len(cells) > 0 {
		cells[0].first = true
		cells[len(cells)-1].last = true
	}
	return cells, height
}
func tableRowBorderAllowance(t *docTable, index int) float64 {
	// Continuations only form a merge when a matching restart can be traced
	// through every preceding row, just as in planTableRows.
	mergeStart := func(row, column, span int) *docCell {
		for row >= 0 {
			position := t.Rows[row].Before
			found := false
			for i := range t.Rows[row].Cells {
				cell := &t.Rows[row].Cells[i]
				if position == column && cell.Span == span {
					found = true
					if cell.VMerge == "restart" {
						return cell
					}
					if cell.VMerge != "continue" {
						return nil
					}
					break
				}
				position += cell.Span
			}
			if !found {
				return nil
			}
			row--
		}
		return nil
	}
	width := func(boundary int) float64 {
		tableEdge := "insideH"
		if boundary == 0 {
			tableEdge = "top"
		} else if boundary == len(t.Rows) {
			tableEdge = "bottom"
		}
		fallback, ok := t.BorderEdges[tableEdge]
		if !ok {
			fallback = docBorder{Enabled: t.BorderDefault || (t.BorderEdges == nil && t.Borders), Size: 4}
		}
		maxWidth := 0.0
		measure := func(border docBorder) {
			if border.Enabled {
				lineWidth := float64(border.Size) / 8
				if lineWidth <= 0 {
					lineWidth = 0.5
				}
				maxWidth = math.Max(maxWidth, lineWidth)
			}
		}
		if boundary == 0 || boundary == len(t.Rows) {
			row, side := 0, "top"
			if boundary != 0 {
				row, side = len(t.Rows)-1, "bottom"
			}
			column := t.Rows[row].Before
			for _, cell := range t.Rows[row].Cells {
				border, exists := cell.BorderEdges[side]
				if !exists && cell.VMerge == "continue" {
					if start := mergeStart(row, column, cell.Span); start != nil {
						border, exists = start.BorderEdges[side]
					}
				}
				if !exists {
					border = fallback
				}
				measure(border)
				column += cell.Span
			}
			return maxWidth
		}
		upper, lower := t.Rows[boundary-1], t.Rows[boundary]
		lowerStart := lower.Before
		for _, below := range lower.Cells {
			lowerEnd := lowerStart + below.Span
			upperStart := upper.Before
			covered := 0
			for _, above := range upper.Cells {
				upperEnd := upperStart + above.Span
				left, right := max(lowerStart, upperStart), min(lowerEnd, upperEnd)
				if right > left {
					covered += right - left
					if !(below.VMerge == "continue" && lowerStart == upperStart && lowerEnd == upperEnd && mergeStart(boundary-1, upperStart, above.Span) != nil) {
						a, hasA := below.BorderEdges["top"]
						b, hasB := above.BorderEdges["bottom"]
						measure(resolveCellBorder(a, hasA, b, hasB, fallback))
					}
				}
				upperStart = upperEnd
			}
			if covered < below.Span {
				border, exists := below.BorderEdges["top"]
				if !exists {
					border = fallback
				}
				measure(border)
			}
			lowerStart = lowerEnd
		}
		return maxWidth
	}
	return (width(index) + width(index+1)) / 2
}
func (r *documentRenderer) planTableRows(t *docTable, x float64) []tableRowPlan {
	plans := make([]tableRowPlan, len(t.Rows))
	for i := range t.Rows {
		plans[i].cells, plans[i].height = r.tableRowLayout(t, &t.Rows[i], x)
		plans[i].exact = t.Rows[i].HeightRule == "exact" && t.Rows[i].Height > 0
		plans[i].index = i
		plans[i].total = len(t.Rows)
	}
	hasOverrides := false
	for _, plan := range plans {
		if tableHasCellBorders(plan) {
			hasOverrides = true
			break
		}
	}
	for i := range plans {
		plans[i].tableHasOverrides = hasOverrides
		if i > 0 {
			plans[i].previous = plans[i-1].cells
		}
	}
	type key struct{ column, span int }
	active := map[key]*verticalMerge{}
	var groups []*verticalMerge
	for i := range plans {
		next := map[key]*verticalMerge{}
		for j := range plans[i].cells {
			cell := &plans[i].cells[j]
			k := key{cell.column, cell.cell.Span}
			switch cell.cell.VMerge {
			case "restart":
				g := &verticalMerge{cell: cell.cell, contentHeight: cell.h, refs: []*tableCellPlacement{cell}}
				groups = append(groups, g)
				next[k] = g
			case "continue":
				if g := active[k]; g != nil {
					g.refs = append(g.refs, cell)
					next[k] = g
				}
			}
		}
		active = next
	}
	for _, g := range groups {
		if len(g.refs) < 2 {
			continue
		}
		for _, p := range g.refs {
			p.merge = g
		}
		for i := range plans {
			for j := range plans[i].cells {
				p := &plans[i].cells[j]
				if p.merge == g {
					p.mergeOffset = g.height
					g.height += plans[i].height
				}
			}
		}
	}
	return plans
}
func (p *tableCellPlacement) contentAndOffset(rowHeight float64) (*docCell, float64) {
	if p.merge != nil {
		g := p.merge
		m := resolvedCellMargins(&g.cell)
		padding := twips(m.top + m.bottom)
		return &g.cell, twips(m.top) + cellVerticalOffset(g.cell.VerticalAlign, g.height-padding, g.contentHeight-padding) - p.mergeOffset
	}
	m := resolvedCellMargins(&p.cell)
	padding := twips(m.top + m.bottom)
	return &p.cell, twips(m.top) + cellVerticalOffset(p.cell.VerticalAlign, rowHeight-padding, p.h-padding)
}
func (r *documentRenderer) fillCell(cell tableCellPlacement, top, height float64) {
	color := cell.cell.Fill
	if cell.merge != nil && (color == "" || strings.EqualFold(color, "auto")) {
		color = cell.merge.cell.Fill
	}
	if len(color) != 6 {
		return
	}
	value, err := strconv.ParseUint(color, 16, 24)
	if err != nil {
		return
	}
	r.pdf.SetFillColor(int(value>>16), int(value>>8&255), int(value&255))
	r.pdf.Rect(cell.x, top, cell.w, height, "F")
}
func tableHasCellBorders(plan tableRowPlan) bool {
	for _, cell := range plan.cells {
		if len(cell.cell.BorderEdges) > 0 || cell.merge != nil && len(cell.merge.cell.BorderEdges) > 0 {
			return true
		}
	}
	return false
}

// resolveCellBorder handles the common zero-spacing case: nil suppresses the
// shared edge, none yields to an opposing edge, and wider solid lines win.
func resolveCellBorder(a docBorder, hasA bool, b docBorder, hasB bool, fallback docBorder) docBorder {
	if !hasA && !hasB {
		return fallback
	}
	if !hasA {
		return b
	}
	if !hasB {
		return a
	}
	if a.Style == "nil" || b.Style == "nil" {
		return docBorder{Style: "nil"}
	}
	if !a.Enabled {
		return b
	}
	if !b.Enabled {
		return a
	}
	if b.Size > a.Size {
		return b
	}
	return a
}

func (r *documentRenderer) drawBorder(b docBorder, x1, y1, x2, y2, doubleShift float64) {
	if !b.Enabled {
		return
	}
	width := float64(b.Size) / 8
	if width <= 0 {
		width = 0.5
	}
	red, green, blue := 0, 0, 0
	if c, err := strconv.ParseUint(b.Color, 16, 24); err == nil {
		red, green, blue = int(c>>16), int(c>>8&255), int(c&255)
	}
	r.pdf.SetDrawColor(red, green, blue)
	if b.Style == "double" {
		stroke := width
		offset := width
		dx, dy := x2-x1, y2-y1
		length := math.Hypot(dx, dy)
		if length > 0 {
			nx, ny := -dy/length*offset, dx/length*offset
			x1, y1, x2, y2 = x1+nx*doubleShift, y1+ny*doubleShift, x2+nx*doubleShift, y2+ny*doubleShift
			r.pdf.SetLineWidth(stroke)
			r.pdf.Line(x1+nx, y1+ny, x2+nx, y2+ny)
			r.pdf.Line(x1-nx, y1-ny, x2-nx, y2-ny)
		}
	} else {
		r.pdf.SetLineWidth(width)
		var pattern []float64
		switch b.Style {
		case "dotted":
			pattern = []float64{0.5, 1}
		case "dashed", "dashSmallGap":
			pattern = []float64{8, 2.5}
		case "dotDash":
			pattern = []float64{8, 2.5, 2.5, 2.5}
		case "dotDotDash":
			pattern = []float64{8, 2.5, 2.5, 2.5, 2.5, 2.5}
		}
		if len(pattern) > 0 {
			r.pdf.SetDashPattern(pattern, 0)
		}
		r.pdf.Line(x1, y1, x2, y2)
		if len(pattern) > 0 {
			r.pdf.SetDashPattern(nil, 0)
		}
	}
	r.pdf.SetDrawColor(0, 0, 0)
}

func (r *documentRenderer) drawTableCellBorders(t *docTable, plan tableRowPlan, cell tableCellPlacement, top, height, rowOffset float64) {
	if t.BorderEdges == nil && !plan.tableHasOverrides {
		if t.Borders {
			r.drawCellBorders(cell, top, height, rowOffset, plan.height)
		}
		return
	}
	defaultEnabled := t.BorderDefault
	if t.BorderEdges == nil {
		defaultEnabled = t.Borders
	}
	// Explicit declarations override the default inherited from the table style.
	edge := func(name string) docBorder {
		if b, ok := t.BorderEdges[name]; ok {
			return b
		}
		return docBorder{Enabled: defaultEnabled, Size: 4}
	}
	draw := r.drawBorder
	cellEdge := func(cellSide, tableSide string) docBorder {
		if b, ok := cell.cell.BorderEdges[cellSide]; ok {
			return b
		}
		if cell.merge != nil {
			if b, ok := cell.merge.cell.BorderEdges[cellSide]; ok {
				return b
			}
		}
		return edge(tableSide)
	}
	left, right := "insideV", "insideV"
	if cell.first {
		left = "left"
	}
	if cell.last {
		right = "right"
	}
	if cell.first {
		draw(cellEdge("left", left), cell.x, top, cell.x, top+height, 1.5)
	}
	rightBorder := cellEdge("right", right)
	if !cell.last {
		for _, neighbor := range plan.cells {
			if neighbor.column == cell.column+cell.cell.Span {
				a, hasA := cell.cell.BorderEdges["right"]
				b, hasB := neighbor.cell.BorderEdges["left"]
				rightBorder = resolveCellBorder(a, hasA, b, hasB, edge(right))
				break
			}
		}
	}
	rightShift := 0.0
	if cell.last {
		rightShift = -1.5
	}
	draw(rightBorder, cell.x+cell.w, top, cell.x+cell.w, top+height, rightShift)
	firstMerge := cell.merge == nil || cell.mergeOffset == 0
	lastMerge := cell.merge == nil || cell.mergeOffset+plan.height >= cell.merge.height-0.0001
	if rowOffset <= 0.0001 && firstMerge {
		name := "insideH"
		if plan.index == 0 {
			name = "top"
		}
		if plan.index == 0 {
			draw(cellEdge("top", name), cell.x, top, cell.x+cell.w, top, -1.5)
		} else {
			start, end := cell.x, cell.x+cell.w
			cursor := start
			for _, previous := range plan.previous {
				left, right := math.Max(start, previous.x), math.Min(end, previous.x+previous.w)
				if right <= left {
					continue
				}
				if left > cursor {
					draw(cellEdge("top", name), cursor, top, left, top, 0)
				}
				a, hasA := cell.cell.BorderEdges["top"]
				b, hasB := previous.cell.BorderEdges["bottom"]
				if cell.merge != nil && previous.merge == cell.merge {
					cursor = right
					continue
				}
				draw(resolveCellBorder(a, hasA, b, hasB, edge(name)), left, top, right, top, 0)
				cursor = right
			}
			if cursor < end {
				draw(cellEdge("top", name), cursor, top, end, top, 0)
			}
		}
	}
	if plan.index == plan.total-1 && lastMerge && rowOffset+height >= plan.height-0.0001 {
		draw(cellEdge("bottom", "bottom"), cell.x, top+height, cell.x+cell.w, top+height, 1.5)
	}
	r.pdf.SetDrawColor(0, 0, 0)
}
func (r *documentRenderer) drawCellBorders(cell tableCellPlacement, top, height, rowOffset, rowHeight float64) {
	r.pdf.SetLineWidth(0.5)
	if cell.merge == nil {
		r.pdf.Rect(cell.x, top, cell.w, height, "D")
		return
	}
	r.pdf.Line(cell.x, top, cell.x, top+height)
	r.pdf.Line(cell.x+cell.w, top, cell.x+cell.w, top+height)
	if cell.mergeOffset == 0 && rowOffset <= 0.0001 {
		r.pdf.Line(cell.x, top, cell.x+cell.w, top)
	}
	if cell.mergeOffset+rowHeight >= cell.merge.height-0.0001 && rowOffset+height >= rowHeight-0.0001 {
		r.pdf.Line(cell.x, top+height, cell.x+cell.w, top+height)
	}
}
func (r *documentRenderer) measureNestedTable(t *docTable) float64 {
	var height float64
	for i := range t.Rows {
		_, h := r.tableRowLayout(t, &t.Rows[i], 0)
		height += h
	}
	return height
}
func cellVerticalOffset(align string, rowHeight, cellHeight float64) float64 {
	switch align {
	case "center":
		return (rowHeight - cellHeight) / 2
	case "bottom":
		return rowHeight - cellHeight
	}
	return 0
}
func (r *documentRenderer) collectCellIntervals(cell *docCell, width, start float64, intervals *[]lineInterval) float64 {
	y := start
	for _, block := range cellContent(cell) {
		if p := block.Paragraph; p != nil {
			y += twips(p.Before) + paragraphBorderExtent(p.TopBorder)
			for _, line := range r.lines(*p, width) {
				if line.height > 0 {
					*intervals = append(*intervals, lineInterval{y, y + line.height})
				}
				y += line.height
			}
			y += twips(p.After) + paragraphBorderExtent(p.BottomBorder)
		} else if t := block.Table; t != nil {
			for _, plan := range r.planTableRows(t, 0) {
				for _, cell := range plan.cells {
					content, offset := cell.contentAndOffset(plan.height)
					var spans []lineInterval
					r.collectCellIntervals(content, cell.contentWidth(content), y+offset, &spans)
					for _, span := range spans {
						if span.start < y+plan.height && span.end > y {
							*intervals = append(*intervals, span)
						}
					}
				}
				y += plan.height
			}
		}
	}
	return y
}
func (r *documentRenderer) drawCellContent(cell *docCell, x, y, width, clipTop, clipBottom float64) float64 {
	for _, block := range cellContent(cell) {
		if block.Paragraph != nil {
			y = r.drawParagraphRange(*block.Paragraph, x, y, width, false, clipTop, clipBottom)
		} else if block.Table != nil {
			y = r.drawNestedTable(block.Table, x, y, width, clipTop, clipBottom)
		}
	}
	return y
}
func (r *documentRenderer) drawNestedTable(t *docTable, x, y, width, clipTop, clipBottom float64) float64 {
	x = r.tableX(t, x, width)
	for _, plan := range r.planTableRows(t, x) {
		cells, h := plan.cells, plan.height
		top, bottom := math.Max(y, clipTop), math.Min(y+h, clipBottom)
		if bottom > top {
			for _, cell := range cells {
				r.fillCell(cell, top, bottom-top)
			}
			for _, cell := range cells {
				r.drawTableCellBorders(t, plan, cell, top, bottom-top, top-y)
				content, offset := cell.contentAndOffset(h)
				if plan.exact {
					r.pdf.ClipRect(cell.x, top, cell.w, bottom-top, false)
				}
				m := resolvedCellMargins(content)
				r.drawCellContent(content, cell.x+twips(m.left), y+offset, cell.contentWidth(content), top, bottom)
				if plan.exact {
					r.pdf.ClipEnd()
				}
			}
		}
		y += h
	}
	return y
}

func (r *documentRenderer) drawTableRowSlice(t *docTable, plan tableRowPlan, y, offset, sliceHeight float64) {
	r.trackColumnContent(y, y+sliceHeight)
	for _, cell := range plan.cells {
		r.fillCell(cell, y, sliceHeight)
	}
	for _, cell := range plan.cells {
		r.drawTableCellBorders(t, plan, cell, y, sliceHeight, offset)
		content, cy := cell.contentAndOffset(plan.height)
		if plan.exact {
			r.pdf.ClipRect(cell.x, y, cell.w, sliceHeight, false)
		}
		m := resolvedCellMargins(content)
		r.drawCellContent(content, cell.x+twips(m.left), y-offset+cy, cell.contentWidth(content), y, y+sliceHeight)
		if plan.exact {
			r.pdf.ClipEnd()
		}
	}
}

func (r *documentRenderer) table(t docTable, x, y float64) float64 {
	x = r.tableX(&t, x, r.bodyWidth())
	plans := r.planTableRows(&t, x)
	headerCount, headerHeight := 0, 0.0
	for i, row := range t.Rows {
		if !row.RepeatHeader {
			break
		}
		headerCount++
		headerHeight += plans[i].height
	}
	// A vertical merge is safe to repeat only if all its rows belong to the
	// repeated header. A merge extending into the body cannot be reproduced as
	// a self-contained header without changing its content or borders.
	headerCells := make(map[*tableCellPlacement]bool)
	for i := 0; i < headerCount; i++ {
		for j := range plans[i].cells {
			headerCells[&plans[i].cells[j]] = true
		}
	}
	for i := 0; i < headerCount; i++ {
		for _, cell := range plans[i].cells {
			if cell.merge != nil {
				for _, ref := range cell.merge.refs {
					if !headerCells[ref] {
						headerCount = 0
						break
					}
				}
			}
		}
	}
	headerDrawn := false
	advancePage := func(repeat bool, minContentHeight float64) {
		oldX := r.bodyX()
		r.advanceFlow(y)
		delta := r.bodyX() - oldX
		if delta != 0 {
			for i := range plans {
				for j := range plans[i].cells {
					plans[i].cells[j].x += delta
				}
			}
		}
		y = r.y
		headerDrawn = false
		if !repeat || headerCount == 0 || headerHeight+math.Max(14, minContentHeight) > r.bodyBottom()-r.top {
			return
		}
		r.repeatingTableHeader = true
		for i := 0; i < headerCount; i++ {
			r.drawTableRowSlice(&t, plans[i], y, 0, plans[i].height)
			y += plans[i].height
		}
		r.repeatingTableHeader = false
		headerDrawn = true
	}
	for _, plan := range plans {
		if r.ctx.Err() != nil {
			return y
		}
		cells, height := plan.cells, plan.height
		// Record line extents in row coordinates to find breaks between text lines.
		var intervals []lineInterval
		for _, cell := range cells {
			content, cy := cell.contentAndOffset(height)
			r.collectCellIntervals(content, cell.contentWidth(content), cy, &intervals)
		}
		minContentHeight := 0.0
		for _, span := range intervals {
			minContentHeight = math.Max(minContentHeight, span.end-span.start)
		}
		pageHeight := r.bodyBottom() - r.top
		if height <= pageHeight && y+height > r.bodyBottom() && y > r.top {
			advancePage(plan.index >= headerCount, minContentHeight)
		}
		offset := 0.0
		for offset < height {
			available := r.bodyBottom() - y
			if available <= 0 {
				advancePage(plan.index >= headerCount && !headerDrawn, minContentHeight)
				available = r.bodyBottom() - y
			}
			if available <= 0 {
				return y
			}
			end := math.Min(height, offset+available)
			if end < height {
				// Move the break before any line that would be cut in half.
				for {
					previous := end
					for _, span := range intervals {
						if span.start < end && span.end > end && span.start >= offset {
							end = span.start
						}
					}
					if end == previous {
						break
					}
				}
				if end <= offset {
					if y > r.top {
						advancePage(plan.index >= headerCount && !headerDrawn, minContentHeight)
						continue
					}
					end = math.Min(height, offset+available)
				}
			}
			sliceHeight := end - offset
			r.drawTableRowSlice(&t, plan, y, offset, sliceHeight)
			if plan.index >= headerCount {
				headerDrawn = false
			}
			y += sliceHeight
			offset = end
			if offset < height {
				advancePage(plan.index >= headerCount, minContentHeight)
			}
		}
	}
	return y
}
func validateParagraph(p docParagraph) error {
	check := func(text string) error {
		for _, seg := range splitEmoji(text) {
			if seg.emoji {
				if _, err := emojiImage(seg.text); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := check(p.NumberLabel); err != nil {
		return err
	}
	for _, run := range p.Runs {
		if err := check(run.Text); err != nil {
			return err
		}
		if run.ImageID != "" && (len(run.ImageData) == 0 || run.ImageType == "") {
			return fmt.Errorf("ảnh nhúng %s thiếu dữ liệu hoặc định dạng chưa hỗ trợ", run.ImageID)
		}
	}
	return nil
}

func validateDocument(doc docDocument) error {
	for id, blocks := range doc.Endnotes {
		var noteErr error
		check := func(p *docParagraph) {
			if noteErr != nil {
				return
			}
			for _, run := range p.Runs {
				if run.EndnoteID != "" || run.FootnoteID != "" {
					noteErr = fmt.Errorf("nested note reference in endnote %s is not supported", id)
					return
				}
			}
			noteErr = validateParagraph(*p)
		}
		for _, block := range blocks {
			if block.Paragraph != nil {
				check(block.Paragraph)
			}
			if block.Table != nil {
				walkTableParagraphs(block.Table, check)
			}
		}
		if noteErr != nil {
			return noteErr
		}
	}
	for id, blocks := range doc.Footnotes {
		var noteErr error
		check := func(p *docParagraph) {
			if noteErr != nil {
				return
			}
			for _, run := range p.Runs {
				if run.FootnoteID != "" || run.EndnoteID != "" {
					noteErr = fmt.Errorf("nested note reference in footnote %s is not supported", id)
					return
				}
			}
			noteErr = validateParagraph(*p)
		}
		for _, block := range blocks {
			if block.Paragraph != nil {
				check(block.Paragraph)
			}
			if block.Table != nil {
				walkTableParagraphs(block.Table, check)
			}
		}
		if noteErr != nil {
			return noteErr
		}
	}
	for _, section := range doc.Sections {
		for _, block := range [][]docParagraph{section.Header, section.Footer, section.FirstHeader, section.FirstFooter, section.EvenHeader, section.EvenFooter} {
			for _, p := range block {
				if err := validateParagraph(p); err != nil {
					return err
				}
			}
		}
	}
	for _, p := range append(append([]docParagraph{}, doc.Header...), doc.Footer...) {
		if err := validateParagraph(p); err != nil {
			return err
		}
	}
	for _, b := range doc.Blocks {
		if b.Paragraph != nil {
			if err := validateParagraph(*b.Paragraph); err != nil {
				return err
			}
		}
		if b.Table != nil {
			var tableErr error
			walkTableParagraphs(b.Table, func(p *docParagraph) {
				if tableErr == nil {
					tableErr = validateParagraph(*p)
				}
			})
			if tableErr != nil {
				return tableErr
			}
		}
	}
	return nil
}

// keepWithNext moves a short chain only when it fits on a fresh page.
// Oversized chains fall back to normal pagination so progress is guaranteed.
func (r *documentRenderer) keepWithNext(blocks []docBlock, index int) {
	if index >= len(blocks) || blocks[index].Paragraph == nil || !blocks[index].Paragraph.KeepNext {
		return
	}
	total := 0.0
	foundNext := false
	for i := index; i < len(blocks); i++ {
		block := blocks[i]
		if i > index {
			foundNext = true
		}
		if block.Paragraph != nil {
			p := block.Paragraph
			if i > index && p.PageBreakBefore {
				return
			}
			total += twips(p.Before) + twips(p.After) + paragraphBorderHeight(*p)
			for _, line := range r.lines(*p, r.bodyWidth()) {
				if line.pageBreak || line.columnBreak {
					return
				}
				total += line.height
			}
			if !p.KeepNext {
				break
			}
		} else if block.Table != nil {
			total += r.measureNestedTable(block.Table)
			break
		} else {
			break
		}
		if block.EndsSection {
			return
		}
	}
	usable := r.bodyBottom() - r.top
	if foundNext && total <= usable && r.y+total > r.bodyBottom() && r.y > r.top {
		r.advanceFlow(r.y)
	}
}
func prepareFootnotes(doc *docDocument) error {
	labels := map[string]string{}
	doc.FootnoteSpecs = make(map[string]footnoteNumberSpec)
	sectionIndex := 0
	format, restart, start := "", "", 1
	setSection := func(index int) {
		format, restart, start = doc.FootnoteFormat, doc.FootnoteRestart, doc.FootnoteStart
		if index < len(doc.Sections) {
			sec := doc.Sections[index]
			if sec.FootnoteFormat != "" {
				format = sec.FootnoteFormat
			}
			if sec.FootnoteRestart != "" {
				restart = sec.FootnoteRestart
			}
			if sec.FootnoteStart > 0 {
				start = sec.FootnoteStart
			}
		}
		if start <= 0 {
			start = 1
		}
		if format == "" {
			format = "decimal"
		}
	}
	setSection(sectionIndex)
	nextNumber := start
	var noteErr error
	visit := func(p *docParagraph) {
		for i := range p.Runs {
			run := &p.Runs[i]
			if run.FootnoteID == "" {
				continue
			}
			if _, ok := doc.Footnotes[run.FootnoteID]; !ok {
				noteErr = fmt.Errorf("footnote %s missing", run.FootnoteID)
				continue
			}
			label := labels[run.FootnoteID]
			if label == "" {
				number := nextNumber
				if restart == "eachPage" {
					number = start
				} else {
					nextNumber++
				}
				label = formatNumber(number, format)
				labels[run.FootnoteID] = label
				doc.FootnoteSpecs[run.FootnoteID] = footnoteNumberSpec{format, restart, start, sectionIndex}
			}
			run.Text = label
			if run.Vertical == "" {
				run.Vertical = "superscript"
			}
		}
	}
	for i := range doc.Blocks {
		b := &doc.Blocks[i]
		if b.Paragraph != nil {
			visit(b.Paragraph)
		}
		if b.Table != nil {
			walkTableParagraphs(b.Table, visit)
		}
		if b.EndsSection {
			sectionIndex++
			setSection(sectionIndex)
			if restart == "eachSect" {
				nextNumber = start
			}
		}
	}
	for id, label := range labels {
		mark := func(p *docParagraph) {
			for j := range p.Runs {
				run := &p.Runs[j]
				if run.FootnoteMark {
					run.Text = label + " "
					if run.Vertical == "" {
						run.Vertical = "superscript"
					}
				}
			}
		}
		for _, block := range doc.Footnotes[id] {
			if block.Paragraph != nil {
				mark(block.Paragraph)
			}
			if block.Table != nil {
				walkTableParagraphs(block.Table, mark)
			}
		}
	}
	return noteErr
}

func updatePageFootnoteLabels(doc *docDocument, r *documentRenderer) (bool, error) {
	labels := map[string]string{}
	for page := 1; page <= r.bodyPageCount; page++ {
		counts := map[int]int{}
		for _, id := range r.pageFootnotes[page] {
			spec := doc.FootnoteSpecs[id]
			if spec.restart != "eachPage" {
				continue
			}
			label := formatNumber(spec.start+counts[spec.section], spec.format)
			counts[spec.section]++
			if previous, ok := labels[id]; ok && previous != label {
				return false, fmt.Errorf("footnote %s has conflicting page-based numbers", id)
			}
			labels[id] = label
		}
	}
	changed := false
	setReference := func(p *docParagraph) {
		for i := range p.Runs {
			run := &p.Runs[i]
			if label, ok := labels[run.FootnoteID]; ok && run.Text != label {
				run.Text = label
				changed = true
			}
		}
	}
	for _, block := range doc.Blocks {
		if block.Paragraph != nil {
			setReference(block.Paragraph)
		}
		if block.Table != nil {
			walkTableParagraphs(block.Table, setReference)
		}
	}
	for id, label := range labels {
		setMark := func(p *docParagraph) {
			for i := range p.Runs {
				if p.Runs[i].FootnoteMark && p.Runs[i].Text != label+" " {
					p.Runs[i].Text = label + " "
					changed = true
				}
			}
		}
		for _, block := range doc.Footnotes[id] {
			if block.Paragraph != nil {
				setMark(block.Paragraph)
			}
			if block.Table != nil {
				walkTableParagraphs(block.Table, setMark)
			}
		}
	}
	return changed, nil
}

func prepareEndnotes(doc *docDocument) error {
	doc.EndnoteOrder = nil
	labels := map[string]string{}
	start := doc.EndnoteStart
	if start <= 0 {
		start = 1
	}
	format := doc.EndnoteFormat
	if format == "" {
		format = "lowerRoman"
	}
	var noteErr error
	visit := func(p *docParagraph) {
		for i := range p.Runs {
			run := &p.Runs[i]
			if run.EndnoteID == "" {
				continue
			}
			if _, ok := doc.Endnotes[run.EndnoteID]; !ok {
				noteErr = fmt.Errorf("endnote %s missing", run.EndnoteID)
				continue
			}
			label := labels[run.EndnoteID]
			if label == "" {
				label = formatNumber(start+len(labels), format)
				labels[run.EndnoteID] = label
				doc.EndnoteOrder = append(doc.EndnoteOrder, run.EndnoteID)
			}
			run.Text = label
			if run.Vertical == "" {
				run.Vertical = "superscript"
			}
		}
	}
	for _, b := range doc.Blocks {
		if b.Paragraph != nil {
			visit(b.Paragraph)
		}
		if b.Table != nil {
			walkTableParagraphs(b.Table, visit)
		}
	}
	for id, label := range labels {
		mark := func(p *docParagraph) {
			for i := range p.Runs {
				run := &p.Runs[i]
				if run.EndnoteMark {
					run.Text = label + " "
					if run.Vertical == "" {
						run.Vertical = "superscript"
					}
				}
			}
		}
		for _, b := range doc.Endnotes[id] {
			if b.Paragraph != nil {
				mark(b.Paragraph)
			}
			if b.Table != nil {
				walkTableParagraphs(b.Table, mark)
			}
		}
	}
	return noteErr
}

func renderPass(ctx context.Context, doc docDocument, reserve map[int]float64, plan map[int][]footnoteSlice, totalPages int) (*documentRenderer, error) {
	r, err := newRendererWithTotal(ctx, doc, totalPages)
	if err != nil {
		return nil, err
	}
	r.footnoteReserve = reserve
	r.footnotePlan = plan
	sectionIndex := 0
	prevAfter := 0
	prevStyle := ""
	prevContextual := false
	for i, block := range doc.Blocks {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if block.Paragraph != nil {
			if prevContextual && block.Paragraph.Contextual && prevStyle == block.Paragraph.Style {
				r.y -= twips(prevAfter)
			} else if prevAfter > 0 && block.Paragraph.Before > 0 {
				r.y -= twips(min(prevAfter, block.Paragraph.Before))
			}
			r.keepWithNext(doc.Blocks, i)
			prevStyle = block.Paragraph.Style
			prevContextual = block.Paragraph.Contextual
			prevAfter = block.Paragraph.After
			r.y = r.drawParagraph(*block.Paragraph, r.bodyX(), r.y, r.bodyWidth(), true)
		} else if block.Table != nil {
			prevAfter = 0
			prevContextual = false
			r.y = r.table(*block.Table, r.bodyX(), r.y)
		}
		if block.EndsSection && sectionIndex+1 < len(doc.Sections) {
			r.finishColumns(r.y)
			sectionIndex++
			sec := doc.Sections[sectionIndex]
			oldW, oldH := r.pageWidth, r.pageHeight
			newPage := sec.BreakType != "continuous" || sec.PageWidth > 0 && twips(sec.PageWidth) != oldW || sec.PageHeight > 0 && twips(sec.PageHeight) != oldH
			if newPage {
				r.finishFootnotes()
			}
			physicalPage := r.pdf.PageNo()
			if newPage {
				physicalPage++
			}
			r.configurePageNumber(sec, physicalPage)
			r.sectionStartPage = physicalPage
			r.setSection(sec)
			r.setColumns(sec)
			if sec.BreakType != "continuous" || oldW != r.pageWidth || oldH != r.pageHeight {
				r.newPage()
			}
			prevAfter = 0
			prevContextual = false
			prevStyle = ""
		}
	}
	if len(doc.EndnoteOrder) > 0 {
		r.finishColumns(r.y)
		r.newPage()
		for _, id := range doc.EndnoteOrder {
			for _, block := range doc.Endnotes[id] {
				if block.Paragraph != nil {
					r.y = r.drawParagraph(*block.Paragraph, r.bodyX(), r.y, r.bodyWidth(), true)
				}
				if block.Table != nil {
					r.y = r.table(*block.Table, r.bodyX(), r.y)
				}
			}
		}
	}
	r.bodyPageCount = r.pdf.PageNo()
	lastNotePage := r.bodyPageCount
	for page := range plan {
		if page > lastNotePage {
			lastNotePage = page
		}
	}
	for r.pdf.PageNo() < lastNotePage {
		r.newPage()
	}
	r.finishFootnotes()
	r.finishColumns(r.y)
	return r, nil
}

func renderDOCX(ctx context.Context, doc docDocument) ([]byte, error) {
	if err := validateDocument(doc); err != nil {
		return nil, err
	}
	if err := prepareFootnotes(&doc); err != nil {
		return nil, err
	}
	if err := prepareEndnotes(&doc); err != nil {
		return nil, err
	}
	reserve := map[int]float64{}
	plan := map[int][]footnoteSlice{}
	var r *documentRenderer
	var err error
	totalPages := 1
	for pass := 0; pass < 32; pass++ {
		r, err = renderPass(ctx, doc, reserve, plan, totalPages)
		if err != nil {
			return nil, err
		}
		labelsChanged, err := updatePageFootnoteLabels(&doc, r)
		if err != nil {
			return nil, err
		}
		newPlan, needed, err := r.planFootnotes()
		if err != nil {
			return nil, err
		}
		changed := labelsChanged || !reflect.DeepEqual(plan, newPlan)
		if r.totalPagesUsed && totalPages != r.pdf.PageNo() {
			totalPages = r.pdf.PageNo()
			changed = true
		}
		for page, height := range needed {
			if height > reserve[page]+0.01 {
				reserve[page] = height
				changed = true
			}
		}
		plan = newPlan
		if !changed {
			break
		}
		if pass == 31 {
			return nil, fmt.Errorf("pagination did not converge")
		}
	}
	r.flushForeground()
	// Add annotations only after all destinations have actually been rendered.
	// SetPage does not change fpdf's current page height, so adjust Y for pages
	// with a different height when returning to them to add their annotations.
	lastPage := r.pdf.PageNo()
	for _, link := range r.bookmarkLinks {
		if id, ok := r.bookmarks[link.name]; ok {
			r.pdf.SetPage(link.page)
			r.pdf.Link(link.x, link.y+r.pageHeight-link.pageHeight, link.width, link.height, id)
		}
	}
	r.pdf.SetPage(lastPage)
	var output bytes.Buffer
	if err = r.pdf.Output(&output); err != nil {
		return nil, fmt.Errorf("render PDF: %w", err)
	}
	return output.Bytes(), nil
}
