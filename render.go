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
	image                            []byte
	imageType                        string
	imageHeight                      float64
	actualText                       string
	imageWidth                       float64
}
type textLine struct {
	parts         []fragment
	width, height float64
	baseline      float64
	pageBreak     bool
}
type documentRenderer struct {
	pdf                                                *fpdf.Fpdf
	pageWidth, pageHeight, left, right, top, bottom, y float64
	ctx                                                context.Context
	header, footer                                     []docParagraph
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
func newRenderer(ctx context.Context, d docDocument) (*documentRenderer, error) {
	w, h := twips(d.PageWidth), twips(d.PageHeight)
	if w <= 0 {
		w = 595.3
	}
	if h <= 0 {
		h = 841.9
	}
	r := &documentRenderer{ctx: ctx, pageWidth: w, pageHeight: h, left: twips(d.MarginLeft), right: twips(d.MarginRight), top: twips(d.MarginTop), bottom: twips(d.MarginBottom), footnotes: d.Footnotes, pageFootnotes: map[int][]string{}, pageFootnoteMetrics: map[int]footnotePageMetrics{}, pageMetrics: map[int]footnotePageMetrics{}, finishedFootnotes: map[int]bool{}}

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
	r.newPage()
	return r, nil
}
func (r *documentRenderer) newPage() {
	r.finishFootnotes()
	r.pdf.AddPageFormat("P", fpdf.SizeType{Wd: r.pageWidth, Ht: r.pageHeight})
	r.pageMetrics[r.pdf.PageNo()] = footnotePageMetrics{r.pageWidth, r.pageHeight, r.left, r.right, r.top, r.bottom}
	r.y = r.top
	width := r.pageWidth - r.left - r.right
	headerY := r.headerDistance
	for _, p := range r.header {
		headerY = r.drawParagraph(p, r.left, headerY, width, false)
	}
	footerHeight := 0.0
	for _, p := range r.footer {
		footerHeight += twips(p.Before + p.After)
		for _, line := range r.lines(p, width) {
			footerHeight += line.height
		}
	}
	footerY := r.pageHeight - r.footerDistance - footerHeight
	for _, p := range r.footer {
		footerY = r.drawParagraph(p, r.left, footerY, width, false)
	}
}
func (r *documentRenderer) setSection(sec docSection) {
	if sec.PageWidth > 0 {
		r.pageWidth = twips(sec.PageWidth)
	}
	if sec.PageHeight > 0 {
		r.pageHeight = twips(sec.PageHeight)
	}
	r.left, r.right, r.top, r.bottom = twips(sec.MarginLeft), twips(sec.MarginRight), twips(sec.MarginTop), twips(sec.MarginBottom)
	r.header, r.footer = sec.Header, sec.Footer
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
			r.drawNestedTable(block.Table, r.left, y-part.offset, y, y+part.height)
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
				if !line.pageBreak {
					if first < 0 {
						first = i
					}
					last = i
				}
			}
			for i, line := range lines {
				if line.pageBreak {
					result = append(result, footnoteSlice{id: id, block: index, offset: offset, width: width, pageBreak: true})
					continue
				}
				h := line.height
				if i == first {
					h += twips(p.Before)
				}
				if i == last {
					h += twips(p.After) + paragraphBorderHeight(*p)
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
					breakInCell = breakInCell || run.PageBreak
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
					r.collectCellIntervals(content, math.Max(cell.w-10.8, 1), offset+start, &intervals)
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
	tabWidth := func() float64 {
		position := twips(p.Left) + line.width
		if first && p.NumberLabel == "" {
			position += twips(p.FirstLine)
		}
		next := math.Inf(1)
		for _, stop := range p.Tabs {
			v := twips(stop)
			if v > position+0.001 && v < next {
				next = v
			}
		}
		if math.IsInf(next, 1) {
			next = (math.Floor(position/36) + 1) * 36
		}
		return next - position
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
	for _, run := range p.Runs {
		if run.Bookmark != "" {
			line.parts = append(line.parts, fragment{bookmark: run.Bookmark})
			continue
		}
		if run.PageNumber {
			run.Text = strconv.Itoa(r.pdf.PageNo())
		}
		if run.TotalPages {
			run.Text = "{nb}"
		}
		if run.PageBreak {
			if len(line.parts) > 0 {
				flush()
			}
			lines = append(lines, textLine{pageBreak: true})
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
			if w > available() {
				h *= available() / w
				w = available()
			}
			if line.width > 0 && line.width+w > available() {
				flush()
			}
			line.parts = append(line.parts, fragment{width: w, image: run.ImageData, imageType: run.ImageType, imageHeight: h, link: run.Link})
			line.width += w
			line.height = math.Max(line.height, h)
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
		for _, segment := range splitEmoji(run.Text) {
			if segment.emoji {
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
					if token == "\n" {
						flush()
						continue
					}
					f := fragment{text: token, family: fontFamily(run.Font), style: style, size: fontSize, link: run.Link, underline: run.Underline || run.Link != "", color: run.Color, strike: run.Strike, highlight: run.Highlight, baselineShift: baselineShift, characterSpacing: twips(run.CharacterSpacing), footnoteID: run.FootnoteID}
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
						f.width = tabWidth()
					} else {
						f.width = r.measure(f)
					}
					if line.width > 0 && line.width+f.width > available() && (strings.TrimSpace(token) != "" || f.tab) {
						flush()
						if f.tab {
							f.width = tabWidth()
						}
					}

					if len(line.parts) == 0 && !f.tab && strings.TrimSpace(token) == "" {
						continue
					}
					if !f.tab && f.width > available() && strings.TrimSpace(token) != "" {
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
}

func (r *documentRenderer) drawFloating(img floatingImage) {
	name := fmt.Sprintf("image-%x", sha256.Sum256(img.data))
	opts := fpdf.ImageOptions{ImageType: img.imageType, ReadDpi: true}
	r.pdf.RegisterImageOptionsReader(name, opts, bytes.NewReader(img.data))
	// SetPage does not change FPDF's current page-height state; compensate when
	// appending a foreground object to a page of another size.
	adjustedY := img.y + r.pageHeight - img.pageHeight
	r.pdf.ImageOptions(name, img.x, adjustedY, img.width, img.height, false, opts, 0, "")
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
	default:
		x += a.OffsetX
	}
	switch a.AlignV {
	case "center":
		y += (yHeight - run.ImageHeight) / 2
	case "bottom", "outside":
		y += yHeight - run.ImageHeight
	default:
		y += a.OffsetY
	}
	img := floatingImage{page: r.pdf.PageNo(), pageHeight: r.pageHeight, x: x, y: y, width: run.ImageWidth, height: run.ImageHeight, data: run.ImageData, imageType: run.ImageType}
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
func (r *documentRenderer) drawParagraphRange(p docParagraph, x, y, width float64, breakPages bool, clipTop, clipBottom float64) float64 {
	if p.PageBreakBefore && breakPages {
		r.newPage()
		y = r.y
	}
	y += twips(p.Before)
	for _, shape := range p.Shapes {
		if y+shape.Top < clipTop || y+shape.Top >= clipBottom {
			continue
		}
		r.pdf.SetLineWidth(0.5)
		r.pdf.Line(x+shape.Left, y+shape.Top, x+shape.Left+shape.Width, y+shape.Top+shape.Height)
	}
	lines := r.lines(p, width)
	if p.KeepLines && breakPages {
		total := 0.0
		explicitBreak := false
		for _, line := range lines {
			total += line.height
			if line.pageBreak {
				explicitBreak = true
			}
		}
		usable := r.bodyBottom() - r.top
		if !explicitBreak && total <= usable && y+total > r.bodyBottom() && y > r.top {
			r.newPage()
			y = r.y
		}
	}
	for i, line := range lines {
		if line.pageBreak {
			if breakPages {
				r.newPage()
				y = r.y
			}
			continue
		}
		if breakPages && y+line.height > r.bodyBottom() {
			r.newPage()
			y = r.y
		}
		if y < clipTop-0.0001 || y >= clipBottom-0.0001 {
			y += line.height
			continue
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
			if part.footnoteID != "" {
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
				imageY := y + line.height - part.imageHeight + part.baselineShift
				r.pdf.ImageOptions(name, left, imageY, imageWidth, part.imageHeight, false, opts, 0, "")
				r.addLink(part.link, left, imageY, imageWidth, part.imageHeight)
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
			r.drawBorder(border, x, lineY, x+width, lineY)
		}
		y += float64(border.Space) + borderWidth
	}
	return y + twips(p.After)
}
func paragraphBorderHeight(p docParagraph) float64 {
	if !p.BottomBorder.Enabled {
		return 0
	}
	width := float64(p.BottomBorder.Size) / 8
	if width <= 0 {
		width = 0.5
	}
	return float64(p.BottomBorder.Space) + width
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
		h := r.measureCellContent(&cell, math.Max(w-10.8, 1))
		cells = append(cells, tableCellPlacement{cell: cell, x: x, w: w, h: h, column: grid})
		height = math.Max(height, h)
		x += w
		grid += cell.Span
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
		return &g.cell, cellVerticalOffset(g.cell.VerticalAlign, g.height, g.contentHeight) - p.mergeOffset
	}
	return &p.cell, cellVerticalOffset(p.cell.VerticalAlign, rowHeight, p.h)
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

func (r *documentRenderer) drawBorder(b docBorder, x1, y1, x2, y2 float64) {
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
		stroke := math.Max(width/3, 0.2)
		offset := width / 3
		dx, dy := x2-x1, y2-y1
		length := math.Hypot(dx, dy)
		if length > 0 {
			nx, ny := -dy/length*offset, dx/length*offset
			r.pdf.SetLineWidth(stroke)
			r.pdf.Line(x1+nx, y1+ny, x2+nx, y2+ny)
			r.pdf.Line(x1-nx, y1-ny, x2-nx, y2-ny)
		}
	} else {
		r.pdf.SetLineWidth(width)
		var pattern []float64
		switch b.Style {
		case "dotted":
			pattern = []float64{width, 2 * width}
		case "dashed", "dashSmallGap":
			pattern = []float64{4 * width, 2 * width}
		case "dotDash":
			pattern = []float64{4 * width, 2 * width, width, 2 * width}
		case "dotDotDash":
			pattern = []float64{4 * width, 2 * width, width, 2 * width, width, 2 * width}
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
		draw(cellEdge("left", left), cell.x, top, cell.x, top+height)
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
	draw(rightBorder, cell.x+cell.w, top, cell.x+cell.w, top+height)
	firstMerge := cell.merge == nil || cell.mergeOffset == 0
	lastMerge := cell.merge == nil || cell.mergeOffset+plan.height >= cell.merge.height-0.0001
	if rowOffset <= 0.0001 && firstMerge {
		name := "insideH"
		if plan.index == 0 {
			name = "top"
		}
		if plan.index == 0 {
			draw(cellEdge("top", name), cell.x, top, cell.x+cell.w, top)
		} else {
			start, end := cell.x, cell.x+cell.w
			cursor := start
			for _, previous := range plan.previous {
				left, right := math.Max(start, previous.x), math.Min(end, previous.x+previous.w)
				if right <= left {
					continue
				}
				if left > cursor {
					draw(cellEdge("top", name), cursor, top, left, top)
				}
				a, hasA := cell.cell.BorderEdges["top"]
				b, hasB := previous.cell.BorderEdges["bottom"]
				if cell.merge != nil && previous.merge == cell.merge {
					cursor = right
					continue
				}
				draw(resolveCellBorder(a, hasA, b, hasB, edge(name)), left, top, right, top)
				cursor = right
			}
			if cursor < end {
				draw(cellEdge("top", name), cursor, top, end, top)
			}
		}
	}
	if plan.index == plan.total-1 && lastMerge && rowOffset+height >= plan.height-0.0001 {
		draw(cellEdge("bottom", "bottom"), cell.x, top+height, cell.x+cell.w, top+height)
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
			y += twips(p.Before)
			for _, line := range r.lines(*p, width) {
				if line.height > 0 {
					*intervals = append(*intervals, lineInterval{y, y + line.height})
				}
				y += line.height
			}
			y += twips(p.After) + paragraphBorderHeight(*p)
		} else if t := block.Table; t != nil {
			for _, plan := range r.planTableRows(t, 0) {
				for _, cell := range plan.cells {
					content, offset := cell.contentAndOffset(plan.height)
					var spans []lineInterval
					r.collectCellIntervals(content, math.Max(cell.w-10.8, 1), y+offset, &spans)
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
			y = r.drawNestedTable(block.Table, x, y, clipTop, clipBottom)
		}
	}
	return y
}
func (r *documentRenderer) drawNestedTable(t *docTable, x, y, clipTop, clipBottom float64) float64 {
	x += twips(t.Indent) - 5.4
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
				r.drawCellContent(content, cell.x+5.4, y+offset, math.Max(cell.w-10.8, 1), top, bottom)
				if plan.exact {
					r.pdf.ClipEnd()
				}
			}
		}
		y += h
	}
	return y
}
func (r *documentRenderer) table(t docTable, x, y float64) float64 {
	x += twips(t.Indent) - 5.4
	plans := r.planTableRows(&t, x)
	for _, plan := range plans {
		if r.ctx.Err() != nil {
			return y
		}
		cells, height := plan.cells, plan.height
		pageHeight := r.bodyBottom() - r.top
		if height <= pageHeight && y+height > r.bodyBottom() && y > r.top {
			r.newPage()
			y = r.y
		}
		// Record line extents in row coordinates to find breaks between text lines.
		var intervals []lineInterval
		for _, cell := range cells {
			content, cy := cell.contentAndOffset(height)
			r.collectCellIntervals(content, math.Max(cell.w-10.8, 1), cy, &intervals)
		}
		offset := 0.0
		for offset < height {
			available := r.bodyBottom() - y
			if available <= 0 {
				r.newPage()
				y = r.y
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
						r.newPage()
						y = r.y
						continue
					}
					end = math.Min(height, offset+available)
				}
			}
			sliceHeight := end - offset
			for _, cell := range cells {
				r.fillCell(cell, y, sliceHeight)
			}
			for _, cell := range cells {
				r.drawTableCellBorders(&t, plan, cell, y, sliceHeight, offset)
				content, cy := cell.contentAndOffset(height)
				if plan.exact {
					r.pdf.ClipRect(cell.x, y, cell.w, sliceHeight, false)
				}
				r.drawCellContent(content, cell.x+5.4, y-offset+cy, math.Max(cell.w-10.8, 1), y, y+sliceHeight)
				if plan.exact {
					r.pdf.ClipEnd()
				}
			}
			y += sliceHeight
			offset = end
			if offset < height {
				r.newPage()
				y = r.y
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
		for _, p := range section.Header {
			if err := validateParagraph(p); err != nil {
				return err
			}
		}
		for _, p := range section.Footer {
			if err := validateParagraph(p); err != nil {
				return err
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
			for _, line := range r.lines(*p, r.pageWidth-r.left-r.right) {
				if line.pageBreak {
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
		r.newPage()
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

func renderPass(ctx context.Context, doc docDocument, reserve map[int]float64, plan map[int][]footnoteSlice) (*documentRenderer, error) {
	r, err := newRenderer(ctx, doc)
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
			r.y = r.drawParagraph(*block.Paragraph, r.left, r.y, r.pageWidth-r.left-r.right, true)
		} else if block.Table != nil {
			prevAfter = 0
			prevContextual = false
			r.y = r.table(*block.Table, r.left, r.y)
		}
		if block.EndsSection && sectionIndex+1 < len(doc.Sections) {
			sectionIndex++
			sec := doc.Sections[sectionIndex]
			oldW, oldH := r.pageWidth, r.pageHeight
			if sec.BreakType != "continuous" || sec.PageWidth > 0 && twips(sec.PageWidth) != oldW || sec.PageHeight > 0 && twips(sec.PageHeight) != oldH {
				r.finishFootnotes()
			}
			r.setSection(sec)
			if sec.BreakType != "continuous" || oldW != r.pageWidth || oldH != r.pageHeight {
				r.newPage()
			}
			prevAfter = 0
			prevContextual = false
			prevStyle = ""
		}
	}
	if len(doc.EndnoteOrder) > 0 {
		r.newPage()
		for _, id := range doc.EndnoteOrder {
			for _, block := range doc.Endnotes[id] {
				if block.Paragraph != nil {
					r.y = r.drawParagraph(*block.Paragraph, r.left, r.y, r.pageWidth-r.left-r.right, true)
				}
				if block.Table != nil {
					r.y = r.table(*block.Table, r.left, r.y)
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
	for pass := 0; pass < 32; pass++ {
		r, err = renderPass(ctx, doc, reserve, plan)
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
			return nil, fmt.Errorf("footnote pagination did not converge")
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
