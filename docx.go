package main

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"strconv"
	"strings"
)

// DOCX uses twentieths of a point (twips) for most layout measurements.
type xmlNode struct {
	Name     xml.Name
	Attr     []xml.Attr
	Text     string
	Children []*xmlNode
}

func (n *xmlNode) child(name string) *xmlNode {
	if n == nil {
		return nil
	}
	for _, c := range n.Children {
		if c.Name.Local == name {
			return c
		}
	}
	return nil
}
func (n *xmlNode) children(name string) []*xmlNode {
	var out []*xmlNode
	if n != nil {
		for _, c := range n.Children {
			if c.Name.Local == name {
				out = append(out, c)
			}
		}
	}
	return out
}
func (n *xmlNode) attr(name string) string {
	if n != nil {
		for _, a := range n.Attr {
			if a.Name.Local == name {
				return a.Value
			}
		}
	}
	return ""
}
func (n *xmlNode) number(name string) int { i, _ := strconv.Atoi(n.attr(name)); return i }
func parseXML(r io.Reader) (*xmlNode, error) {
	d := xml.NewDecoder(r)
	var stack []*xmlNode
	var root *xmlNode
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch v := tok.(type) {
		case xml.StartElement:
			n := &xmlNode{Name: v.Name, Attr: v.Attr}
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.Children = append(p.Children, n)
			} else {
				root = n
			}
			stack = append(stack, n)
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].Text += string(v)
			}
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		}
	}
	if root == nil {
		return nil, errors.New("empty XML")
	}
	return root, nil
}

func (n *xmlNode) descendant(name string) *xmlNode {
	if n == nil {
		return nil
	}
	if n.Name.Local == name {
		return n
	}
	for _, c := range n.Children {
		if found := c.descendant(name); found != nil {
			return found
		}
	}
	return nil
}

type vmlPicture struct {
	node   *xmlNode
	preset string
}

func (n *xmlNode) vmlPictures(preset string) []vmlPicture {
	if n == nil {
		return nil
	}
	if n.Name.Local == "AlternateContent" {
		preset = n.child("Choice").descendant("prstGeom").attr("prst")
	}
	if n.Name.Local == "pict" {
		return []vmlPicture{{node: n, preset: preset}}
	}
	var result []vmlPicture
	for _, child := range n.Children {
		result = append(result, child.vmlPictures(preset)...)
	}
	return result
}

func vmlStyle(style string) map[string]string {
	values := make(map[string]string)
	for _, part := range strings.Split(style, ";") {
		pair := strings.SplitN(part, ":", 2)
		if len(pair) == 2 {
			values[strings.TrimSpace(pair[0])] = strings.TrimSpace(pair[1])
		}
	}
	return values
}

func vmlPoints(s string) float64 {
	s = strings.TrimSpace(s)
	factor := 1.0
	if strings.HasSuffix(s, "in") {
		factor = 72
		s = strings.TrimSuffix(s, "in")
	} else if strings.HasSuffix(s, "mm") {
		factor = 72 / 25.4
		s = strings.TrimSuffix(s, "mm")
	} else if strings.HasSuffix(s, "cm") {
		factor = 72 / 2.54
		s = strings.TrimSuffix(s, "cm")
	} else {
		s = strings.TrimSuffix(s, "pt")
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v * factor
}

func vmlCropFraction(s string) int {
	s = strings.TrimSpace(s)
	divisor := 1.0
	if strings.HasSuffix(s, "f") {
		divisor = 65536
		s = strings.TrimSuffix(s, "f")
	} else if strings.HasSuffix(s, "%") {
		divisor = 100
		s = strings.TrimSuffix(s, "%")
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	v = v / divisor * 100000
	if v < -100000000 || v > 100000000 {
		return 0
	}
	return int(math.Round(v))
}

type imageAnchor struct {
	RelativeH, RelativeV, AlignH, AlignV, Wrap string
	OffsetX, OffsetY                           float64
	Behind                                     bool
}
type imageStroke struct {
	Color string
	Width float64
}
type docRun struct {
	Bookmark                string
	FootnoteID              string
	FootnoteMark            bool
	EndnoteID               string
	EndnoteMark             bool
	CharacterSpacing        int
	Anchor                  *imageAnchor
	Text                    string
	Bold, Italic            bool
	Size                    int
	Font                    string
	Underline               bool
	Strike                  bool
	Caps, SmallCaps         bool
	Highlight, Vertical     string
	Color, Link             string
	PageNumber              bool
	TotalPages              bool
	FieldFormat             string
	PageBreak               bool
	ColumnBreak             bool
	ImageID, ImageType      string
	ImageData               []byte
	ImageWidth, ImageHeight float64
	ImageCrop               [4]int
	ImageFlip               [2]bool
	ImageRotation           float64
	ImageStroke             *imageStroke
}
type docShape struct {
	Left, Top, Width, Height float64
	Kind, Fill, Stroke       string
	DashStyle, EndCap        string
	StrokeWidth              float64
	NoStroke, NoFill         bool
	Shadow                   *shapeShadow
}
type shapeShadow struct {
	OffsetX, OffsetY, Opacity float64
	Color                     string
}
type docBorder struct {
	Style       string
	Enabled     bool
	Size, Space int
	Color       string
}
type docParagraph struct {
	LineRule                                    string
	Fill                                        string
	KeepLines, KeepNext                         bool
	BottomBorder                                docBorder
	TopBorder, LeftBorder, RightBorder          docBorder
	Shapes                                      []docShape
	Tabs                                        []int
	TabAlign                                    map[int]string
	NumberID                                    string
	NumberLevel                                 int
	NumberLabel                                 string
	HasIndent                                   bool
	PageBreakBefore                             bool
	Runs                                        []docRun
	Align                                       string
	Left, Right, FirstLine, Before, After, Line int
	DefaultSize                                 int
	Style                                       string
	Contextual                                  bool
}
type docCell struct {
	BorderEdges   map[string]docBorder
	Fill          string
	VMerge        string
	Blocks        []docBlock
	VerticalAlign string
	Span          int
	Width         int
	Margins       *cellMargins
	Paragraphs    []docParagraph
}
type docRow struct {
	Height        int
	HeightRule    string
	Before, After int
	RepeatHeader  bool
	Cells         []docCell
}
type docTable struct {
	BorderEdges   map[string]docBorder
	BorderDefault bool
	Borders       bool
	Grid          []int
	Indent        int
	Align         string
	Margins       *cellMargins
	Rows          []docRow
}
type docBlock struct {
	Paragraph   *docParagraph
	Table       *docTable
	EndsSection bool
}
type docSection struct {
	Header, Footer                                                           []docParagraph
	FirstHeader, FirstFooter, EvenHeader, EvenFooter                         []docParagraph
	HeaderBlocks, FooterBlocks                                               []docBlock
	FirstHeaderBlocks, FirstFooterBlocks, EvenHeaderBlocks, EvenFooterBlocks []docBlock
	TitlePage                                                                bool
	HeaderDistance, FooterDistance                                           int
	PageWidth, PageHeight, MarginLeft, MarginRight, MarginTop, MarginBottom  int
	BreakType                                                                string
	FootnoteFormat, FootnoteRestart                                          string
	FootnoteStart                                                            int
	PageStart                                                                int
	HasPageStart                                                             bool
	PageFormat                                                               string
	ColumnCount, ColumnGap                                                   int
	ColumnSeparator                                                          bool
}
type footnoteNumberSpec struct {
	format, restart string
	start, section  int
}
type docDocument struct {
	Sections                       []docSection
	ModernTableAlignment           bool
	EvenAndOddHeaders              bool
	Footnotes                      map[string][]docBlock
	FootnoteFormat                 string
	FootnoteStart                  int
	FootnoteRestart                string
	FootnoteSpecs                  map[string]footnoteNumberSpec
	Endnotes                       map[string][]docBlock
	EndnoteOrder                   []string
	EndnoteFormat                  string
	EndnoteStart                   int
	Header, Footer                 []docParagraph
	HeaderDistance, FooterDistance int

	Blocks                                                                  []docBlock
	Tables                                                                  []docTable
	PageWidth, PageHeight, MarginLeft, MarginRight, MarginTop, MarginBottom int
}

func fieldNumberFormat(instruction string) string {
	parts := strings.Fields(instruction)
	for i := 0; i+1 < len(parts); i++ {
		if parts[i] != `\*` {
			continue
		}
		switch strings.ToLower(parts[i+1]) {
		case "arabic":
			return "decimal"
		case "roman":
			if parts[i+1] == strings.ToUpper(parts[i+1]) {
				return "upperRoman"
			}
			return "lowerRoman"
		case "alphabetic":
			if parts[i+1] == strings.ToUpper(parts[i+1]) {
				return "upperLetter"
			}
			return "lowerLetter"
		}
	}
	return ""
}

func on(n *xmlNode) bool {
	if n == nil {
		return false
	}
	v := n.attr("val")
	return v != "0" && v != "false" && v != "off"
}

type paragraphStyle struct {
	after      *int
	contextual bool
	run        *xmlNode
	basedOn    string
	paragraph  *xmlNode
	table      *xmlNode
}

type cellMargins struct{ left, right, top, bottom int }

func applyCellMargins(m *cellMargins, node *xmlNode) {
	if node == nil {
		return
	}
	for _, side := range node.Children {
		if side.attr("type") != "" && side.attr("type") != "dxa" {
			continue
		}
		if side.attr("w") == "" {
			continue
		}
		switch side.Name.Local {
		case "left", "start":
			m.left = side.number("w")
		case "right", "end":
			m.right = side.number("w")
		case "top":
			m.top = side.number("w")
		case "bottom":
			m.bottom = side.number("w")
		}
	}
}

func applyTableStyleMargins(m *cellMargins, name string, styles map[string]paragraphStyle, seen map[string]bool) {
	if name == "" || seen[name] {
		return
	}
	seen[name] = true
	style := styles[name]
	applyTableStyleMargins(m, style.basedOn, styles, seen)
	applyCellMargins(m, style.table.child("tblCellMar"))
}

func tableStyleAlignment(name string, styles map[string]paragraphStyle, seen map[string]bool) string {
	if name == "" || seen[name] {
		return ""
	}
	seen[name] = true
	style := styles[name]
	align := tableStyleAlignment(style.basedOn, styles, seen)
	if value := style.table.child("jc").attr("val"); value != "" {
		align = value
	}
	return align
}

func applyRunProperties(run *docRun, pr *xmlNode) {
	if pr == nil {
		return
	}
	if n := pr.child("b"); n != nil {
		run.Bold = on(n)
	}
	if n := pr.child("i"); n != nil {
		run.Italic = on(n)
	}
	if n := pr.child("u"); n != nil {
		run.Underline = on(n) && n.attr("val") != "none"
	}
	if n := pr.child("strike"); n != nil {
		run.Strike = on(n)
	}
	if n := pr.child("caps"); n != nil {
		run.Caps = on(n)
	}
	if n := pr.child("smallCaps"); n != nil {
		run.SmallCaps = on(n)
	}
	if n := pr.child("dstrike"); n != nil {
		run.Strike = on(n)
	}
	if n := pr.child("highlight"); n != nil {
		run.Highlight = n.attr("val")
	}
	if n := pr.child("vertAlign"); n != nil {
		run.Vertical = n.attr("val")
	}

	if n := pr.child("sz"); n != nil {
		run.Size = n.number("val")
	}
	if n := pr.child("spacing"); n != nil {
		run.CharacterSpacing = n.number("val")
	}
	if n := pr.child("rFonts"); n != nil {
		if f := n.attr("ascii"); f != "" {
			run.Font = f
		}
	}
	if n := pr.child("color"); n != nil {
		run.Color = n.attr("val")
	}
}
func applyRunStyle(run *docRun, name string, styles map[string]paragraphStyle, seen map[string]bool) {
	if name == "" || seen[name] {
		return
	}
	seen[name] = true
	style := styles[name]
	applyRunStyle(run, style.basedOn, styles, seen)
	applyRunProperties(run, style.run)
}
func applyParagraphProperties(p *docParagraph, pr *xmlNode) {
	if pr == nil {
		return
	}
	if jc := pr.child("jc"); jc != nil {
		p.Align = jc.attr("val")
	}
	if shading := pr.child("shd"); shading != nil {
		p.Fill = shading.attr("fill")
	}
	for name, target := range map[string]*docBorder{"top": &p.TopBorder, "left": &p.LeftBorder, "bottom": &p.BottomBorder, "right": &p.RightBorder} {
		if border := pr.child("pBdr").child(name); border != nil {
			v := border.attr("val")
			*target = docBorder{Style: v, Enabled: v != "" && v != "nil" && v != "none", Size: border.number("sz"), Space: border.number("space"), Color: border.attr("color")}
		}
	}
	if tabs := pr.child("tabs"); tabs != nil {
		if p.TabAlign == nil {
			p.TabAlign = make(map[int]string)
		}
		for _, tab := range tabs.children("tab") {
			if tab.attr("pos") == "" {
				continue
			}
			position := tab.number("pos")
			filtered := p.Tabs[:0]
			for _, existing := range p.Tabs {
				if existing != position {
					filtered = append(filtered, existing)
				}
			}
			p.Tabs = filtered
			delete(p.TabAlign, position)
			if tab.attr("val") != "clear" {
				p.Tabs = append(p.Tabs, position)
				p.TabAlign[position] = tab.attr("val")
			}
		}
	}
	if br := pr.child("pageBreakBefore"); br != nil {
		p.PageBreakBefore = on(br)
	}
	if keep := pr.child("keepLines"); keep != nil {
		p.KeepLines = on(keep)
	}
	if keep := pr.child("keepNext"); keep != nil {
		p.KeepNext = on(keep)
	}
	if context := pr.child("contextualSpacing"); context != nil {
		p.Contextual = on(context)
	}
	if ind := pr.child("ind"); ind != nil {
		for _, a := range ind.Attr {
			v, _ := strconv.Atoi(a.Value)
			switch a.Name.Local {
			case "left", "start":
				p.Left = v
			case "right", "end":
				p.Right = v
			case "firstLine":
				p.FirstLine = v
			case "hanging":
				p.FirstLine = -v
			}
		}
	}
	if sp := pr.child("spacing"); sp != nil {
		if rule := sp.attr("lineRule"); rule != "" {
			p.LineRule = rule
		}
		for _, a := range sp.Attr {
			v, _ := strconv.Atoi(a.Value)
			switch a.Name.Local {
			case "before":
				p.Before = v
			case "after":
				p.After = v
			case "line":
				p.Line = v
			}
		}
	}
	if size := pr.child("rPr").child("sz"); size != nil {
		p.DefaultSize = size.number("val")
	}
}
func applyParagraphStyle(p *docParagraph, name string, styles map[string]paragraphStyle, seen map[string]bool) {
	if name == "" || seen[name] {
		return
	}
	seen[name] = true
	style := styles[name]
	applyParagraphStyle(p, style.basedOn, styles, seen)
	applyParagraphProperties(p, style.paragraph)
	if style.contextual {
		p.Contextual = true
	}
	if style.after != nil {
		p.After = *style.after
	}
}
func parseParagraph(n *xmlNode, defaultAfter int, styles map[string]paragraphStyle) docParagraph {
	return parseParagraphWithTableStyle(n, defaultAfter, styles, nil)
}
func parseParagraphWithTableStyle(n *xmlNode, defaultAfter int, styles map[string]paragraphStyle, tableStyle *xmlNode) docParagraph {
	p := docParagraph{After: defaultAfter}
	applyParagraphProperties(&p, styles[""].paragraph)
	applyParagraphProperties(&p, tableStyle)
	pr := n.child("pPr")
	p.Style = pr.child("pStyle").attr("val")
	applyParagraphStyle(&p, p.Style, styles, map[string]bool{})
	applyParagraphProperties(&p, pr)
	if p.DefaultSize == 0 {
		var defaults docRun
		applyRunProperties(&defaults, styles[""].run)
		applyRunStyle(&defaults, p.Style, styles, map[string]bool{})
		p.DefaultSize = defaults.Size
	}
	p.HasIndent = pr.child("ind") != nil
	numPr := pr.child("numPr")
	if numPr == nil {
		seen := map[string]bool{}
		for id := p.Style; id != "" && !seen[id]; {
			seen[id] = true
			st := styles[id]
			if st.paragraph.child("numPr") != nil {
				numPr = st.paragraph.child("numPr")
				break
			}
			id = st.basedOn
		}
	}
	p.NumberID = numPr.child("numId").attr("val")
	p.NumberLevel = numPr.child("ilvl").number("val")
	type fieldState struct {
		instruction string
		result      bool
		hasText     bool
		simple      bool
		marker      *docRun
	}
	var fields []fieldState
	var walk func(*xmlNode, string, string, string)
	walk = func(node *xmlNode, link string, field string, fieldFormat string) {
		switch node.Name.Local {
		case "hyperlink":
			link = node.attr("id")
			if link == "" && node.attr("anchor") != "" {
				link = "#" + node.attr("anchor")
			}
		case "bookmarkStart":
			if name := node.attr("name"); name != "" {
				p.Runs = append(p.Runs, docRun{Bookmark: name})
			}
			return
		case "fldSimple":
			parts := strings.Fields(strings.ToUpper(node.attr("instr")))
			if len(parts) > 0 {
				field = parts[0]
			}
			fieldFormat = fieldNumberFormat(node.attr("instr"))
			fields = append(fields, fieldState{instruction: node.attr("instr"), result: true, simple: true})
			defer func() {
				current := fields[len(fields)-1]
				fields = fields[:len(fields)-1]
				if !current.hasText && (field == "PAGE" || field == "NUMPAGES") {
					marker := docRun{Link: link, PageNumber: field == "PAGE", TotalPages: field == "NUMPAGES", FieldFormat: fieldFormat}
					if current.marker != nil {
						marker = *current.marker
					} else {
						applyRunProperties(&marker, styles[""].run)
						applyRunStyle(&marker, p.Style, styles, map[string]bool{})
					}
					marker.Text = "0"
					p.Runs = append(p.Runs, marker)
				}
			}()
		case "r":
			rp := node.child("rPr")
			dr := docRun{Link: link, PageNumber: field == "PAGE", TotalPages: field == "NUMPAGES", FieldFormat: fieldFormat}
			applyRunProperties(&dr, styles[""].run)
			applyRunStyle(&dr, p.Style, styles, map[string]bool{})
			applyRunStyle(&dr, rp.child("rStyle").attr("val"), styles, map[string]bool{})
			applyRunProperties(&dr, rp)
			if len(fields) > 0 && fields[len(fields)-1].simple && fields[len(fields)-1].marker == nil {
				marker := dr
				fields[len(fields)-1].marker = &marker
			}
			flush := func() {
				if dr.Text != "" {
					p.Runs = append(p.Runs, dr)
					dr.Text = ""
				}
			}
			appendDrawing := func(drawing *xmlNode) bool {
				if drawing == nil {
					return false
				}
				blip, extent := drawing.descendant("blip"), drawing.descendant("extent")
				if blip == nil || extent == nil || blip.attr("embed") == "" {
					return false
				}
				flush()
				image := docRun{ImageID: blip.attr("embed"), ImageWidth: float64(extent.number("cx")) / 12700, ImageHeight: float64(extent.number("cy")) / 12700, Link: link}
				if crop := drawing.descendant("srcRect"); crop != nil {
					image.ImageCrop = [4]int{crop.number("l"), crop.number("t"), crop.number("r"), crop.number("b")}
				}
				if transform := drawing.descendant("spPr").child("xfrm"); transform != nil {
					isTrue := func(s string) bool { s = strings.ToLower(s); return s == "1" || s == "true" || s == "on" }
					image.ImageFlip = [2]bool{isTrue(transform.attr("flipH")), isTrue(transform.attr("flipV"))}
					if rotation, err := strconv.ParseFloat(transform.attr("rot"), 64); err == nil && !math.IsNaN(rotation) && !math.IsInf(rotation, 0) {
						image.ImageRotation = math.Mod(rotation/60000, 360)
					}
				}
				if click := drawing.descendant("hlinkClick"); click != nil && click.attr("id") != "" {
					image.Link = click.attr("id")
				}
				if anchor := drawing.child("anchor"); anchor != nil {
					image.Anchor = parseImageAnchor(anchor)
				}
				p.Runs = append(p.Runs, image)
				return true
			}
			appendVMLImage := func(pict *xmlNode) {
				if pict == nil {
					return
				}
				shape, data := pict.descendant("shape"), pict.descendant("imagedata")
				if shape == nil || data == nil || data.attr("id") == "" {
					return
				}
				style := vmlStyle(shape.attr("style"))
				flush()
				image := docRun{ImageID: data.attr("id"), ImageWidth: vmlPoints(style["width"]), ImageHeight: vmlPoints(style["height"]), Link: link}
				if rotation, err := strconv.ParseFloat(style["rotation"], 64); err == nil && !math.IsNaN(rotation) && !math.IsInf(rotation, 0) {
					image.ImageRotation = math.Mod(rotation, 360)
				}
				for _, axis := range strings.Fields(style["flip"]) {
					if axis == "x" {
						image.ImageFlip[0] = true
					}
					if axis == "y" {
						image.ImageFlip[1] = true
					}
				}
				stroke := strings.ToLower(shape.attr("stroked"))
				if stroke != "f" && stroke != "false" && stroke != "0" {
					width := vmlPoints(shape.attr("strokeweight"))
					if width <= 0 {
						width = 0.75
					}
					image.ImageStroke = &imageStroke{Color: shape.attr("strokecolor"), Width: width}
				}
				image.ImageCrop = [4]int{vmlCropFraction(data.attr("cropleft")), vmlCropFraction(data.attr("croptop")), vmlCropFraction(data.attr("cropright")), vmlCropFraction(data.attr("cropbottom"))}
				if style["position"] == "absolute" {
					a := &imageAnchor{RelativeH: "column", RelativeV: "paragraph", Wrap: "none", OffsetX: vmlPoints(style["margin-left"]), OffsetY: vmlPoints(style["margin-top"])}
					switch style["mso-position-horizontal-relative"] {
					case "page", "margin":
						a.RelativeH = style["mso-position-horizontal-relative"]
					case "left-margin":
						a.RelativeH = "leftMargin"
					case "right-margin":
						a.RelativeH = "rightMargin"
					}
					switch style["mso-position-vertical-relative"] {
					case "page", "margin":
						a.RelativeV = style["mso-position-vertical-relative"]
					case "top-margin":
						a.RelativeV = "topMargin"
					case "bottom-margin":
						a.RelativeV = "bottomMargin"
					}
					switch style["mso-position-horizontal"] {
					case "left", "center", "right", "inside", "outside":
						a.AlignH = style["mso-position-horizontal"]
					}
					switch style["mso-position-vertical"] {
					case "top", "center", "bottom", "inside", "outside":
						a.AlignV = style["mso-position-vertical"]
					}
					if z, err := strconv.Atoi(style["z-index"]); err == nil && z < 0 {
						a.Behind = true
					}
					image.Anchor = a
				}
				p.Runs = append(p.Runs, image)
			}
			for _, v := range node.Children {
				switch v.Name.Local {
				case "t":
					if len(fields) > 0 && fields[len(fields)-1].result {
						current := &fields[len(fields)-1]
						instruction := strings.Fields(strings.ToUpper(current.instruction))
						if len(instruction) > 0 && (instruction[0] == "PAGE" || instruction[0] == "NUMPAGES") && current.hasText {
							continue
						}
						current.hasText = current.hasText || v.Text != ""
						if len(instruction) > 0 {
							dr.PageNumber = instruction[0] == "PAGE"
							dr.TotalPages = instruction[0] == "NUMPAGES"
							dr.FieldFormat = fieldNumberFormat(current.instruction)
						}
					}
					dr.Text += v.Text
				case "fldChar":
					flush()
					switch v.attr("fldCharType") {
					case "begin":
						fields = append(fields, fieldState{})
					case "separate":
						if len(fields) > 0 {
							fields[len(fields)-1].result = true
						}
					case "end":
						if len(fields) > 0 {
							current := fields[len(fields)-1]
							instruction := strings.Fields(strings.ToUpper(current.instruction))
							if current.result && !current.hasText && len(instruction) > 0 && (instruction[0] == "PAGE" || instruction[0] == "NUMPAGES") {
								marker := dr
								marker.Text = "0"
								marker.PageNumber = instruction[0] == "PAGE"
								marker.TotalPages = instruction[0] == "NUMPAGES"
								marker.FieldFormat = fieldNumberFormat(current.instruction)
								p.Runs = append(p.Runs, marker)
							}
							fields = fields[:len(fields)-1]
						}
						dr.PageNumber = field == "PAGE"
						dr.TotalPages = field == "NUMPAGES"
						dr.FieldFormat = fieldFormat
					}
				case "instrText":
					if len(fields) > 0 {
						fields[len(fields)-1].instruction += v.Text
					}
				case "tab":
					dr.Text += "\t"
				case "footnoteReference":
					flush()
					marker := dr
					marker.FootnoteID = v.attr("id")
					p.Runs = append(p.Runs, marker)
				case "footnoteRef":
					flush()
					marker := dr
					marker.FootnoteMark = true
					p.Runs = append(p.Runs, marker)
				case "endnoteReference":
					flush()
					marker := dr
					marker.EndnoteID = v.attr("id")
					p.Runs = append(p.Runs, marker)
				case "endnoteRef":
					flush()
					marker := dr
					marker.EndnoteMark = true
					p.Runs = append(p.Runs, marker)
				case "br":
					if v.attr("type") == "page" {
						flush()
						p.Runs = append(p.Runs, docRun{PageBreak: true})
					} else if v.attr("type") == "column" {
						flush()
						p.Runs = append(p.Runs, docRun{ColumnBreak: true})
					} else {
						dr.Text += "\n"
					}
				case "drawing":
					appendDrawing(v)
				case "pict":
					appendVMLImage(v)
				case "AlternateContent":
					drawing := v.child("Choice").descendant("drawing")
					if !strings.Contains(drawing.descendant("graphicData").attr("uri"), "wordprocessingShape") {
						if !appendDrawing(drawing) {
							appendVMLImage(v.child("Fallback").descendant("pict"))
						}
					} else {
						appendVMLImage(v.child("Fallback").descendant("pict"))
					}
				}
			}
			flush()
			for _, picture := range node.vmlPictures("") {
				pict := picture.node
				shape := pict.descendant("shape")
				kind := ""
				if shape == nil {
					shape = pict.descendant("rect")
					kind = "rect"
				} else {
					switch shape.attr("type") {
					case "#_x0000_t32":
						kind = "line"
					case "#_x0000_t5":
						kind = "triangle"
					case "#_x0000_t110":
						kind = "diamond"
					case "#_x0000_t13":
						kind = "arrow"
					case "#_x0000_t96":
						kind = "smiley"
					}
					if kind == "" && picture.preset == "round2SameRect" {
						kind = "roundTop"
					}
				}
				if shape != nil && kind != "" {
					vals := vmlStyle(shape.attr("style"))
					strokeWidth := vmlPoints(shape.attr("strokeweight"))
					isFalse := func(value string) bool { return value == "f" || value == "false" || value == "0" }
					s := docShape{Left: vmlPoints(vals["margin-left"]), Top: vmlPoints(vals["margin-top"]), Width: vmlPoints(vals["width"]), Height: vmlPoints(vals["height"]), Kind: kind, Fill: shape.attr("fillcolor"), Stroke: shape.attr("strokecolor"), StrokeWidth: strokeWidth, NoStroke: isFalse(shape.attr("stroked")), NoFill: isFalse(shape.attr("filled"))}
					s.DashStyle = shape.child("stroke").attr("dashstyle")
					s.EndCap = shape.child("stroke").attr("endcap")
					if shadow := shape.child("shadow"); shadow != nil && !isFalse(shadow.attr("on")) {
						s.Shadow = &shapeShadow{OffsetX: 2, OffsetY: 2, Opacity: 1, Color: shadow.attr("color")}
						if parts := strings.Split(shadow.attr("offset"), ","); len(parts) == 2 {
							s.Shadow.OffsetX, s.Shadow.OffsetY = vmlPoints(parts[0]), vmlPoints(parts[1])
						}
						if opacity := shadow.attr("opacity"); opacity != "" {
							value, err := strconv.ParseFloat(strings.TrimSuffix(opacity, "f"), 64)
							if err == nil && !math.IsNaN(value) && !math.IsInf(value, 0) {
								if strings.HasSuffix(opacity, "f") {
									value /= 65536
								}
								s.Shadow.Opacity = math.Max(0, math.Min(1, value))
							}
						}
					}
					p.Shapes = append(p.Shapes, s)
				}
			}
			return
		}
		for _, child := range node.Children {
			walk(child, link, field, fieldFormat)
		}
	}
	for _, child := range n.Children {
		if child.Name.Local != "pPr" {
			walk(child, "", "", "")
		}
	}
	return p
}

func nodeText(n *xmlNode) string {
	if n == nil {
		return ""
	}
	return strings.TrimSpace(n.Text)
}
func parseImageAnchor(node *xmlNode) *imageAnchor {
	h, v := node.child("positionH"), node.child("positionV")
	offset := func(n *xmlNode) float64 {
		if n == nil {
			return 0
		}
		value, _ := strconv.ParseFloat(strings.TrimSpace(n.Text), 64)
		return value / 12700
	}
	a := &imageAnchor{RelativeH: h.attr("relativeFrom"), RelativeV: v.attr("relativeFrom"), AlignH: nodeText(h.child("align")), AlignV: nodeText(v.child("align")), OffsetX: offset(h.child("posOffset")), OffsetY: offset(v.child("posOffset")), Behind: node.attr("behindDoc") == "1" || node.attr("behindDoc") == "true", Wrap: "square"}
	for _, c := range node.Children {
		switch c.Name.Local {
		case "wrapNone":
			a.Wrap = "none"
		case "wrapTopAndBottom":
			a.Wrap = "topAndBottom"
		case "wrapTight":
			a.Wrap = "tight"
		case "wrapThrough":
			a.Wrap = "through"
		}
	}
	if node.attr("simplePos") == "1" || node.attr("simplePos") == "true" {
		pos := node.child("simplePos")
		a.RelativeH = "page"
		a.RelativeV = "page"
		a.OffsetX = float64(pos.number("x")) / 12700
		a.OffsetY = float64(pos.number("y")) / 12700
	}
	return a
}

// contentChildren unwraps structural containers while preserving document order.
// Deleted revisions and control metadata must never become visible body content.
func contentChildren(n *xmlNode) []*xmlNode {
	var out []*xmlNode
	var walk func(*xmlNode)
	walk = func(node *xmlNode) {
		if node == nil {
			return
		}
		for _, c := range node.Children {
			switch c.Name.Local {
			case "p", "tbl":
				out = append(out, c)
			case "sdt", "sdtContent", "customXml", "ins", "smartTag":
				walk(c)
			}
		}
	}
	walk(n)
	return out
}
func parseBorderEdges(borders *xmlNode) map[string]docBorder {
	result := map[string]docBorder{}
	for _, side := range borders.Children {
		name := side.Name.Local
		switch name {
		case "start":
			name = "left"
		case "end":
			name = "right"
		}
		v := side.attr("val")
		result[name] = docBorder{Style: v, Enabled: v != "" && v != "none" && v != "nil", Size: side.number("sz"), Color: side.attr("color")}
	}
	return result
}
func parseTable(n *xmlNode, defaultAfter int, styles map[string]paragraphStyle) docTable {
	pr := n.child("tblPr")
	tableStyle := styles[pr.child("tblStyle").attr("val")].paragraph
	if style := styles[pr.child("tblStyle").attr("val")]; style.after != nil {
		defaultAfter = *style.after
	}
	margins := cellMargins{left: 108, right: 108}
	applyTableStyleMargins(&margins, styles["\x00default_table"].basedOn, styles, map[string]bool{})
	applyTableStyleMargins(&margins, pr.child("tblStyle").attr("val"), styles, map[string]bool{})
	applyCellMargins(&margins, pr.child("tblCellMar"))
	align := tableStyleAlignment(styles["\x00default_table"].basedOn, styles, map[string]bool{})
	if v := tableStyleAlignment(pr.child("tblStyle").attr("val"), styles, map[string]bool{}); v != "" {
		align = v
	}
	if v := pr.child("jc").attr("val"); v != "" {
		align = v
	}
	t := docTable{Indent: pr.child("tblInd").number("w"), Align: align, Margins: &margins, Borders: pr.child("tblStyle").attr("val") == "TableGrid", BorderDefault: pr.child("tblStyle").attr("val") == "TableGrid"}
	if borders := pr.child("tblBorders"); borders != nil {
		t.BorderEdges = parseBorderEdges(borders)
		t.Borders = pr.child("tblStyle").attr("val") == "TableGrid"
		for _, border := range t.BorderEdges {
			if border.Enabled {
				t.Borders = true
			}
		}
		if len(t.BorderEdges) == 6 {
			allDisabled := true
			for _, border := range t.BorderEdges {
				if border.Enabled {
					allDisabled = false
				}
			}
			if allDisabled {
				t.Borders = false
			}
		}
	}

	for _, col := range n.child("tblGrid").children("gridCol") {
		t.Grid = append(t.Grid, col.number("w"))
	}
	for _, r := range n.children("tr") {
		pr := r.child("trPr")
		row := docRow{Before: pr.child("gridBefore").number("val"), After: pr.child("gridAfter").number("val"), Height: pr.child("trHeight").number("val"), HeightRule: pr.child("trHeight").attr("hRule"), RepeatHeader: on(pr.child("tblHeader"))}
		for _, c := range r.children("tc") {
			cp := c.child("tcPr")
			cellMargin := margins
			applyCellMargins(&cellMargin, cp.child("tcMar"))
			cell := docCell{Span: cp.child("gridSpan").number("val"), Width: cp.child("tcW").number("w"), VerticalAlign: cp.child("vAlign").attr("val"), Margins: &cellMargin}
			if borders := cp.child("tcBorders"); borders != nil {
				cell.BorderEdges = parseBorderEdges(borders)
			}
			if shading := cp.child("shd"); shading != nil && shading.attr("val") != "nil" {
				cell.Fill = shading.attr("fill")
			}
			if cell.Span == 0 {
				cell.Span = 1
			}
			if merge := cp.child("vMerge"); merge != nil {
				cell.VMerge = merge.attr("val")
				if cell.VMerge == "" {
					cell.VMerge = "continue"
				}
			}

			children := contentChildren(c)
			hasNested := false
			for _, child := range children {
				if child.Name.Local == "tbl" {
					hasNested = true
				}
			}
			for _, child := range children {
				switch child.Name.Local {
				case "p":
					p := parseParagraphWithTableStyle(child, defaultAfter, styles, tableStyle)
					cell.Paragraphs = append(cell.Paragraphs, p)
					if hasNested {
						cell.Blocks = append(cell.Blocks, docBlock{Paragraph: &p})
					}
				case "tbl":
					nested := parseTable(child, defaultAfter, styles)
					cell.Blocks = append(cell.Blocks, docBlock{Table: &nested})
				}
			}
			row.Cells = append(row.Cells, cell)
		}
		t.Rows = append(t.Rows, row)
	}
	return t
}
func cellContent(cell *docCell) []docBlock {
	if len(cell.Blocks) > 0 {
		return cell.Blocks
	}
	blocks := make([]docBlock, len(cell.Paragraphs))
	for i := range cell.Paragraphs {
		blocks[i].Paragraph = &cell.Paragraphs[i]
	}
	return blocks
}
func walkTableParagraphs(t *docTable, visit func(*docParagraph)) {
	for ri := range t.Rows {
		for ci := range t.Rows[ri].Cells {
			for _, block := range cellContent(&t.Rows[ri].Cells[ci]) {
				if block.Paragraph != nil {
					visit(block.Paragraph)
				}
				if block.Table != nil {
					walkTableParagraphs(block.Table, visit)
				}
			}
		}
	}
}
func parseDOCX(data []byte) (docDocument, error) {
	var doc docDocument
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return doc, err
	}
	roots := map[string]*xmlNode{}
	media := map[string][]byte{}
	var total uint64
	for _, f := range z.File {
		if strings.HasPrefix(f.Name, "word/") {
			total += f.UncompressedSize64
			if total > 64<<20 {
				return doc, errors.New("uncompressed document too large")
			}
		}
		if strings.HasPrefix(f.Name, "word/media/") {
			if f.UncompressedSize64 > 16<<20 {
				return doc, errors.New("image too large")
			}
			r, e := f.Open()
			if e != nil {
				return doc, e
			}
			data, e := io.ReadAll(io.LimitReader(r, 16<<20))
			r.Close()
			if e != nil {
				return doc, e
			}
			media[f.Name] = data
			continue
		}
		if f.Name != "word/numbering.xml" && f.Name != "word/styles.xml" && f.Name != "word/settings.xml" && f.Name != "word/document.xml" && f.Name != "word/_rels/document.xml.rels" && f.Name != "word/footnotes.xml" && f.Name != "word/_rels/footnotes.xml.rels" && f.Name != "word/endnotes.xml" && f.Name != "word/_rels/endnotes.xml.rels" && !strings.HasPrefix(f.Name, "word/header") && !strings.HasPrefix(f.Name, "word/footer") && !strings.HasPrefix(f.Name, "word/_rels/header") && !strings.HasPrefix(f.Name, "word/_rels/footer") {
			continue
		}
		if !strings.HasSuffix(f.Name, ".xml") && !strings.HasSuffix(f.Name, ".rels") {
			continue
		}
		if f.UncompressedSize64 > 32<<20 {
			return doc, errors.New("document XML too large")
		}
		r, e := f.Open()
		if e != nil {
			return doc, e
		}
		node, e := parseXML(io.LimitReader(r, 32<<20))
		r.Close()
		if e != nil {
			return doc, e
		}
		roots[f.Name] = node
	}
	root := roots["word/document.xml"]

	if root == nil {
		return doc, errors.New("word/document.xml missing")
	}
	for _, setting := range roots["word/settings.xml"].child("compat").children("compatSetting") {
		if setting.attr("name") == "compatibilityMode" && setting.number("val") >= 15 {
			doc.ModernTableAlignment = true
		}
	}
	doc.EvenAndOddHeaders = on(roots["word/settings.xml"].child("evenAndOddHeaders"))
	defaultAfter := 0
	styles := map[string]paragraphStyle{}
	if rootStyles := roots["word/styles.xml"]; rootStyles != nil {
		defaultAfter = rootStyles.child("docDefaults").child("pPrDefault").child("pPr").child("spacing").number("after")
		styles[""] = paragraphStyle{run: rootStyles.child("docDefaults").child("rPrDefault").child("rPr"), paragraph: rootStyles.child("docDefaults").child("pPrDefault").child("pPr")}
		for _, st := range rootStyles.children("style") {
			pr := st.child("pPr")
			style := paragraphStyle{contextual: on(pr.child("contextualSpacing")), run: st.child("rPr"), basedOn: st.child("basedOn").attr("val"), paragraph: pr, table: st.child("tblPr")}
			if spacing := pr.child("spacing"); spacing != nil {
				for _, a := range spacing.Attr {
					if a.Name.Local == "after" {
						v := spacing.number("after")
						style.after = &v
					}
				}
			}
			styles[st.attr("styleId")] = style
			if st.attr("type") == "table" && (st.attr("default") == "1" || st.attr("default") == "true" || st.attr("default") == "on") {
				styles["\x00default_table"] = paragraphStyle{basedOn: st.attr("styleId")}
			}
		}
	}
	body := root.child("body")
	if body == nil {
		return doc, errors.New("document body missing")
	}
	rels := relationshipTargets(roots["word/_rels/document.xml.rels"])
	nodes := contentChildren(body)
	var sectionNodes []*xmlNode
	for _, n := range nodes {
		if n.Name.Local == "p" {
			if sect := n.child("pPr").child("sectPr"); sect != nil {
				sectionNodes = append(sectionNodes, sect)
			}
		}
	}
	sectionNodes = append(sectionNodes, body.child("sectPr"))
	section := docSection{MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440, HeaderDistance: 720, FooterDistance: 720}
	for _, node := range sectionNodes {
		section = readSection(node, section, rels, roots, media, defaultAfter, styles)
		doc.Sections = append(doc.Sections, section)
	}
	first := doc.Sections[0]
	doc.PageWidth, doc.PageHeight = first.PageWidth, first.PageHeight
	doc.MarginLeft, doc.MarginRight, doc.MarginTop, doc.MarginBottom = first.MarginLeft, first.MarginRight, first.MarginTop, first.MarginBottom
	doc.Header, doc.Footer = first.Header, first.Footer
	doc.HeaderDistance, doc.FooterDistance = first.HeaderDistance, first.FooterDistance

	for _, n := range contentChildren(body) {
		switch n.Name.Local {
		case "p":
			p := parseParagraph(n, defaultAfter, styles)
			doc.Blocks = append(doc.Blocks, docBlock{Paragraph: &p, EndsSection: n.child("pPr").child("sectPr") != nil})
		case "tbl":
			t := parseTable(n, defaultAfter, styles)
			doc.Tables = append(doc.Tables, t)
			doc.Blocks = append(doc.Blocks, docBlock{Table: &t})
		}
	}

	for i := range doc.Blocks {
		b := &doc.Blocks[i]
		if b.Paragraph != nil {
			resolveParagraph(b.Paragraph, rels, media)
		}
		if b.Table != nil {
			walkTableParagraphs(b.Table, func(p *docParagraph) { resolveParagraph(p, rels, media) })
		}
	}
	if footnotes := roots["word/footnotes.xml"]; footnotes != nil {
		doc.Footnotes = make(map[string][]docBlock)
		footnoteRels := relationshipTargets(roots["word/_rels/footnotes.xml.rels"])
		for _, note := range footnotes.children("footnote") {
			if (note.attr("type") != "" && note.attr("type") != "normal") || note.attr("id") == "" {
				continue
			}
			doc.Footnotes[note.attr("id")] = nil
			for _, node := range contentChildren(note) {
				switch node.Name.Local {
				case "p":
					p := parseParagraph(node, defaultAfter, styles)
					resolveParagraph(&p, footnoteRels, media)
					doc.Footnotes[note.attr("id")] = append(doc.Footnotes[note.attr("id")], docBlock{Paragraph: &p})
				case "tbl":
					t := parseTable(node, defaultAfter, styles)
					walkTableParagraphs(&t, func(p *docParagraph) { resolveParagraph(p, footnoteRels, media) })
					doc.Footnotes[note.attr("id")] = append(doc.Footnotes[note.attr("id")], docBlock{Table: &t})
				}
			}
		}
	}
	doc.FootnoteFormat, doc.FootnoteStart = "decimal", 1
	if props := roots["word/settings.xml"].child("footnotePr"); props != nil {
		if v := props.child("numFmt").attr("val"); v != "" {
			doc.FootnoteFormat = v
		}
		if n := props.child("numStart"); n != nil {
			doc.FootnoteStart = n.number("val")
		}
		doc.FootnoteRestart = props.child("numRestart").attr("val")
	}
	doc.EndnoteFormat, doc.EndnoteStart = "lowerRoman", 1
	if props := roots["word/settings.xml"].child("endnotePr"); props != nil {
		if v := props.child("numFmt").attr("val"); v != "" {
			doc.EndnoteFormat = v
		}
		if n := props.child("numStart"); n != nil {
			doc.EndnoteStart = n.number("val")
		}
	}
	if endnotes := roots["word/endnotes.xml"]; endnotes != nil {
		doc.Endnotes = make(map[string][]docBlock)
		rels := relationshipTargets(roots["word/_rels/endnotes.xml.rels"])
		for _, note := range endnotes.children("endnote") {
			if (note.attr("type") != "" && note.attr("type") != "normal") || note.attr("id") == "" {
				continue
			}
			id := note.attr("id")
			doc.Endnotes[id] = nil
			for _, node := range contentChildren(note) {
				switch node.Name.Local {
				case "p":
					p := parseParagraph(node, defaultAfter, styles)
					resolveParagraph(&p, rels, media)
					doc.Endnotes[id] = append(doc.Endnotes[id], docBlock{Paragraph: &p})
				case "tbl":
					t := parseTable(node, defaultAfter, styles)
					walkTableParagraphs(&t, func(p *docParagraph) { resolveParagraph(p, rels, media) })
					doc.Endnotes[id] = append(doc.Endnotes[id], docBlock{Table: &t})
				}
			}
		}
	}

	applyNumbering(&doc, roots["word/numbering.xml"])
	if len(doc.Blocks) == 0 {
		return doc, fmt.Errorf("document has no content")
	}
	return doc, nil
}

func relationshipTargets(root *xmlNode) map[string]string {
	result := map[string]string{}
	for _, rel := range root.children("Relationship") {
		result[rel.attr("Id")] = rel.attr("Target")
	}
	return result
}
func resolveParagraph(p *docParagraph, rels map[string]string, media map[string][]byte) {
	for j := range p.Runs {
		run := &p.Runs[j]
		if url, ok := rels[run.Link]; ok {
			run.Link = url
		}
		if run.ImageID != "" {
			name := path.Join("word", rels[run.ImageID])
			run.ImageData = media[name]
			switch strings.ToLower(path.Ext(name)) {
			case ".png":
				run.ImageType = "PNG"
			case ".jpg", ".jpeg":
				run.ImageType = "JPG"
			}
		}
	}
}

func readSection(node *xmlNode, previous docSection, rels map[string]string, roots map[string]*xmlNode, media map[string][]byte, defaultAfter int, styles map[string]paragraphStyle) docSection {
	sec := previous
	sec.TitlePage = on(node.child("titlePg"))
	sec.ColumnCount, sec.ColumnGap, sec.ColumnSeparator = 1, 720, false
	if cols := node.child("cols"); cols != nil {
		if n := cols.number("num"); n > 0 && n <= 45 {
			sec.ColumnCount = n
		}
		if cols.attr("space") != "" {
			sec.ColumnGap = cols.number("space")
		}
		v := strings.ToLower(cols.attr("sep"))
		sec.ColumnSeparator = v == "1" || v == "true" || v == "on"
	}
	sec.HasPageStart = false
	sec.PageFormat = "decimal"
	if page := node.child("pgNumType"); page != nil {
		if start := page.attr("start"); start != "" {
			if value, err := strconv.Atoi(start); err == nil && value >= 0 {
				sec.PageStart, sec.HasPageStart = value, true
			}
		}
		if format := page.attr("fmt"); format != "" {
			sec.PageFormat = format
		}
	}
	sec.FootnoteFormat, sec.FootnoteRestart, sec.FootnoteStart = "", "", 0
	if props := node.child("footnotePr"); props != nil {
		sec.FootnoteFormat = props.child("numFmt").attr("val")
		sec.FootnoteRestart = props.child("numRestart").attr("val")
		sec.FootnoteStart = props.child("numStart").number("val")
	}
	sec.BreakType = node.child("type").attr("val")
	if sec.BreakType == "" {
		sec.BreakType = "nextPage"
	}
	if pg := node.child("pgSz"); pg != nil {
		if pg.attr("w") != "" {
			sec.PageWidth = pg.number("w")
		}
		if pg.attr("h") != "" {
			sec.PageHeight = pg.number("h")
		}
	}
	if m := node.child("pgMar"); m != nil {
		for _, a := range m.Attr {
			v, _ := strconv.Atoi(a.Value)
			switch a.Name.Local {
			case "left":
				sec.MarginLeft = v
			case "right":
				sec.MarginRight = v
			case "top":
				sec.MarginTop = v
			case "bottom":
				sec.MarginBottom = v
			case "header":
				sec.HeaderDistance = v
			case "footer":
				sec.FooterDistance = v
			}
		}
	}
	if node == nil {
		return sec
	}
	for _, ref := range node.Children {
		if ref.Name.Local != "headerReference" && ref.Name.Local != "footerReference" {
			continue
		}
		kind := ref.attr("type")
		if kind != "default" && kind != "first" && kind != "even" {
			continue
		}
		name := path.Join("word", rels[ref.attr("id")])
		root := roots[name]
		if root == nil {
			continue
		}
		var ps []docParagraph
		var find func(*xmlNode)
		find = func(n *xmlNode) {
			if n.Name.Local == "p" {
				ps = append(ps, parseParagraph(n, defaultAfter, styles))
				return
			}
			for _, c := range n.Children {
				find(c)
			}
		}
		find(root)
		partRels := relationshipTargets(roots[path.Join("word/_rels", path.Base(name)+".rels")])
		for i := range ps {
			resolveParagraph(&ps[i], partRels, media)
		}
		var blocks []docBlock
		for _, child := range contentChildren(root) {
			switch child.Name.Local {
			case "p":
				p := parseParagraph(child, defaultAfter, styles)
				resolveParagraph(&p, partRels, media)
				blocks = append(blocks, docBlock{Paragraph: &p})
			case "tbl":
				t := parseTable(child, defaultAfter, styles)
				walkTableParagraphs(&t, func(p *docParagraph) { resolveParagraph(p, partRels, media) })
				blocks = append(blocks, docBlock{Table: &t})
			}
		}
		hasTable := false
		for _, block := range blocks {
			hasTable = hasTable || block.Table != nil
		}
		if !hasTable {
			blocks = nil
		}
		if ref.Name.Local == "headerReference" {
			switch kind {
			case "default":
				sec.Header = ps
				sec.HeaderBlocks = blocks
			case "first":
				sec.FirstHeader = ps
				sec.FirstHeaderBlocks = blocks
			case "even":
				sec.EvenHeader = ps
				sec.EvenHeaderBlocks = blocks
			}
		} else {
			switch kind {
			case "default":
				sec.Footer = ps
				sec.FooterBlocks = blocks
			case "first":
				sec.FirstFooter = ps
				sec.FirstFooterBlocks = blocks
			case "even":
				sec.EvenFooter = ps
				sec.EvenFooterBlocks = blocks
			}
		}
	}
	return sec
}
