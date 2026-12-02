package main

import (
	"fmt"
	"strconv"
	"strings"
)

type numberingLevel struct {
	start           int
	format, text    string
	left, firstLine int
	hasIndent       bool
}
type listDefinition struct{ levels map[int]numberingLevel }

func readLevel(node *xmlNode, base numberingLevel) numberingLevel {
	if n := node.child("start"); n != nil {
		base.start = n.number("val")
	}
	if n := node.child("numFmt"); n != nil {
		base.format = n.attr("val")
	}
	if n := node.child("lvlText"); n != nil {
		base.text = n.attr("val")
	}
	if n := node.child("pPr").child("ind"); n != nil {
		base.hasIndent = true
		base.left = n.number("left")
		base.firstLine = n.number("firstLine") - n.number("hanging")
	}
	return base
}
func numberingDefinitions(root *xmlNode) map[string]listDefinition {
	abstract := map[string]listDefinition{}
	for _, n := range root.children("abstractNum") {
		def := listDefinition{levels: map[int]numberingLevel{}}
		for _, lvl := range n.children("lvl") {
			def.levels[lvl.number("ilvl")] = readLevel(lvl, numberingLevel{start: 1, format: "decimal"})
		}
		abstract[n.attr("abstractNumId")] = def
	}
	result := map[string]listDefinition{}
	for _, n := range root.children("num") {
		original := abstract[n.child("abstractNumId").attr("val")]
		def := listDefinition{levels: map[int]numberingLevel{}}
		for k, v := range original.levels {
			def.levels[k] = v
		}
		for _, override := range n.children("lvlOverride") {
			i := override.number("ilvl")
			v, ok := def.levels[i]
			if !ok {
				v = numberingLevel{start: 1, format: "decimal"}
			}
			if l := override.child("lvl"); l != nil {
				v = readLevel(l, v)
			}
			if start := override.child("startOverride"); start != nil {
				v.start = start.number("val")
			}
			def.levels[i] = v
		}
		result[n.attr("numId")] = def
	}
	return result
}
func formatNumber(n int, format string) string {
	switch format {
	case "lowerLetter", "upperLetter":
		if n < 1 {
			return strconv.Itoa(n)
		}
		var out string
		for n > 0 {
			n--
			out = string(rune('a'+n%26)) + out
			n /= 26
		}
		if format == "upperLetter" {
			return strings.ToUpper(out)
		}
		return out
	case "lowerRoman", "upperRoman":
		if n < 1 || n > 3999 {
			return strconv.Itoa(n)
		}
		var out strings.Builder
		for _, item := range []struct {
			value  int
			symbol string
		}{{1000, "M"}, {900, "CM"}, {500, "D"}, {400, "CD"}, {100, "C"}, {90, "XC"}, {50, "L"}, {40, "XL"}, {10, "X"}, {9, "IX"}, {5, "V"}, {4, "IV"}, {1, "I"}} {
			for n >= item.value {
				out.WriteString(item.symbol)
				n -= item.value
			}
		}
		v := out.String()
		if format == "lowerRoman" {
			return strings.ToLower(v)
		}
		return v
	case "decimalZero":
		if n >= 0 && n < 10 {
			return fmt.Sprintf("0%d", n)
		}
	}
	return strconv.Itoa(n)
}
func applyNumbering(doc *docDocument, root *xmlNode) {
	defs := numberingDefinitions(root)
	counters := map[string]map[int]int{}
	process := func(p *docParagraph) {
		if p.NumberID == "" || p.NumberID == "0" {
			return
		}
		def, ok := defs[p.NumberID]
		if !ok {
			return
		}
		level, ok := def.levels[p.NumberLevel]
		if !ok {
			return
		}
		state := counters[p.NumberID]
		if state == nil {
			state = map[int]int{}
			counters[p.NumberID] = state
		}
		for i := range state {
			if i > p.NumberLevel {
				delete(state, i)
			}
		}
		if _, ok = state[p.NumberLevel]; !ok {
			state[p.NumberLevel] = level.start
		} else {
			state[p.NumberLevel]++
		}
		label := level.text
		if label == "" && level.format != "bullet" {
			label = fmt.Sprintf("%%%d.", p.NumberLevel+1)
		}
		for i := 0; i <= 8; i++ {
			v, ok := state[i]
			if !ok {
				v = def.levels[i].start
			}
			label = strings.ReplaceAll(label, fmt.Sprintf("%%%d", i+1), formatNumber(v, def.levels[i].format))
		}
		// Wingdings/Symbol use private-use characters for the conventional bullet.
		label = strings.ReplaceAll(label, "\uf0b7", "•")
		label = strings.ReplaceAll(label, "\uf0a7", "▪")
		p.NumberLabel = label
		if !p.HasIndent {
			if level.hasIndent {
				p.Left = level.left
				p.FirstLine = level.firstLine
			} else {
				p.Left = 720
				p.FirstLine = -360
			}
		}
	}
	for i := range doc.Blocks {
		b := &doc.Blocks[i]
		if b.Paragraph != nil {
			process(b.Paragraph)
		}
		if b.Table != nil {
			walkTableParagraphs(b.Table, process)
		}
	}
}
