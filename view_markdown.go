package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	mdtext "github.com/yuin/goldmark/text"

	"ctx-box/locales"
)

// markdownParser renders assistant replies. GFM adds the tables, task
// lists, strikethrough and linkify that coding agents actually write.
var markdownParser = goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser()

// mdDoc is a parsed reply, kept across frames: a view can rebuild many
// times for one event, and a long Claude response should not be parsed
// again for each of them.
type mdDoc struct {
	text   string
	source []byte
	root   ast.Node
}

// markdownEvent renders one event's reply, parsing it once per text.
func (a *app) markdownEvent(c *ui.Context, s skin, e Event, size float32, color ui.Color) {
	doc, ok := a.mdDocs[e.Seq]
	if !ok || doc.text != e.Text {
		source := []byte(e.Text)
		doc = mdDoc{text: e.Text, source: source, root: markdownParser.Parse(mdtext.NewReader(source))}
		a.mdDocs[e.Seq] = doc
	}
	a.renderMarkdown(c, s, doc, size, color)
}

// renderMarkdown lays a parsed reply out as native blocks: paragraphs with
// inline emphasis, headings, lists, block quotes, tables and code wells.
// The timeline's selection scope owns the blocks, so a drag runs from a
// paragraph into the next and into the tools around it.
func (a *app) renderMarkdown(c *ui.Context, s skin, doc mdDoc, size float32, color ui.Color) {
	if strings.TrimSpace(doc.text) == "" || doc.root == nil {
		return
	}
	col := ui.Column(c).Gap(9)
	col.Children(func() {
		a.mdBlocks(c, s, doc.root, doc.source, size, color)
	})
}

func (a *app) mdBlocks(c *ui.Context, s skin, parent ast.Node, source []byte, size float32, color ui.Color) {
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		a.mdBlock(c, s, n, source, size, color)
	}
}

func (a *app) mdBlock(c *ui.Context, s skin, n ast.Node, source []byte, size float32, color ui.Color) {
	switch n := n.(type) {
	case *ast.Heading:
		hsize := size + 4
		switch n.Level {
		case 2:
			hsize = size + 2.5
		case 3:
			hsize = size + 1
		case 4, 5, 6:
			hsize = size + 0.5
		}
		runs := a.mdRuns(c, s, n, source, hsize, mdRunStyle{})
		if len(runs) == 0 {
			return
		}
		ui.RichText(c, runs...).FontSize(hsize).FontWeight(700).
			LineHeight(1.35).TextColor(s.text).PaddingY(2)

	case *ast.Paragraph:
		a.mdParagraph(c, s, n, source, size, color, 0)

	case *ast.TextBlock:
		a.mdParagraph(c, s, n, source, size, color, 0)

	case *ast.FencedCodeBlock:
		a.mdCodeBlock(c, s, string(n.Language(source)), string(n.Lines().Value(source)))

	case *ast.CodeBlock:
		a.mdCodeBlock(c, s, "", string(n.Lines().Value(source)))

	case *ast.List:
		a.mdList(c, s, n, source, size, color)

	case *ast.Blockquote:
		box := ui.Column(c).Padding(8, 12).Radius(7).Gap(6).
			Background(s.userSurface).Border(1, s.hairline)
		box.Children(func() {
			a.mdBlocks(c, s, n, source, size, s.textSoft)
		})

	case *ast.ThematicBreak:
		ui.Row(c).Padding(4, 0).Children(func() {
			ui.Box(c).Height(1).Grow(1).Background(s.hairline)
		})

	case *extast.Table:
		a.mdTable(c, s, n, source, size, color)

	case *ast.HTMLBlock:
		// Raw HTML stays out of the native tree; show nothing rather
		// than leaking markup into the reply.
	case *ast.ListItem:
		// Reachable only through a malformed list; render its content.
		a.mdBlocks(c, s, n, source, size, color)

	default:
		if n.FirstChild() != nil {
			a.mdBlocks(c, s, n, source, size, color)
			return
		}
		runs := a.mdRuns(c, s, n, source, size, mdRunStyle{})
		if len(runs) > 0 {
			ui.RichText(c, runs...).FontSize(size).LineHeight(1.6).TextColor(color)
		}
	}
}

func (a *app) mdParagraph(c *ui.Context, s skin, n ast.Node, source []byte, size float32, color ui.Color, weight int) {
	runs := a.mdRuns(c, s, n, source, size, mdRunStyle{weight: weight})
	if len(runs) == 0 {
		return
	}
	t := ui.RichText(c, runs...).FontSize(size).LineHeight(1.62).TextColor(color)
	if weight > 0 {
		t.FontWeight(weight)
	}
}

// mdRunStyle carries the inline formatting down the inline tree.
type mdRunStyle struct {
	weight int
	italic bool
	strike bool
	link   bool
	code   bool
}

func (a *app) mdRuns(c *ui.Context, s skin, n ast.Node, source []byte, size float32, st mdRunStyle) []ui.Span {
	var spans []ui.Span
	add := func(text string, st mdRunStyle) {
		if text == "" {
			return
		}
		span := ui.Span{
			Text:          text,
			Weight:        st.weight,
			Italic:        st.italic,
			Strikethrough: st.strike,
		}
		if st.link {
			span.Color = s.accent
			span.Underline = true
		}
		if st.code {
			span.Font = "monospace"
			span.Size = max(size-1, 10)
			span.Color = s.text
			span.Background = s.well
			span.Radius = 3
			span.PaddingX = 3
			span.PaddingY = 2
		}
		spans = append(spans, span)
	}
	var walk func(ast.Node, mdRunStyle)
	walk = func(parent ast.Node, st mdRunStyle) {
		for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
			switch n := child.(type) {
			case *ast.Text:
				add(string(n.Segment.Value(source)), st)
				if n.HardLineBreak() {
					add("\n", st)
				} else if n.SoftLineBreak() {
					add(" ", st)
				}
			case *ast.String:
				add(string(n.Value), st)
			case *ast.Emphasis:
				next := st
				if n.Level >= 2 {
					next.weight = 700
				} else {
					next.italic = true
				}
				walk(n, next)
			case *ast.CodeSpan:
				add(mdNodeText(n, source), mdRunStyle{code: true})
			case *ast.Link:
				next := st
				next.link = true
				walk(n, next)
			case *ast.AutoLink:
				add(string(n.Label(source)), mdRunStyle{link: true})
			case *ast.Image:
				alt := strings.TrimSpace(mdNodeText(n, source))
				if alt != "" {
					add("["+alt+"]", mdRunStyle{italic: true, link: true})
				}
			case *extast.TaskCheckBox:
				box := "[ ] "
				if n.IsChecked {
					box = "[x] "
				}
				add(box, mdRunStyle{code: true})
			case *extast.Strikethrough:
				next := st
				next.strike = true
				walk(n, next)
			case *ast.RawHTML:
				// Inline HTML is deliberately not rendered.
			default:
				walk(child, st)
			}
		}
	}
	walk(n, st)
	return spans
}

func (a *app) mdList(c *ui.Context, s skin, n *ast.List, source []byte, size float32, color ui.Color) {
	col := ui.Column(c).Gap(3)
	col.Children(func() {
		idx := n.Start
		if idx == 0 {
			idx = 1
		}
		for item := n.FirstChild(); item != nil; item = item.NextSibling() {
			marker := "•"
			if n.IsOrdered() {
				marker = fmt.Sprintf("%d.", idx)
			}
			row := ui.Row(c).AlignItems(ui.Start).Gap(6)
			row.Children(func() {
				ui.Text(c, marker).FontSize(size).TextColor(s.textMuted).
					Width(20).SingleLine()
				content := ui.Column(c).Grow(1).Gap(4)
				content.Children(func() {
					a.mdListItem(c, s, item, source, size, color)
				})
			})
			idx++
		}
	})
}

func (a *app) mdListItem(c *ui.Context, s skin, item ast.Node, source []byte, size float32, color ui.Color) {
	for child := item.FirstChild(); child != nil; child = child.NextSibling() {
		a.mdBlock(c, s, child, source, size, color)
	}
}

func (a *app) mdCodeBlock(c *ui.Context, s skin, lang, code string) {
	code = strings.TrimSuffix(code, "\n")
	if strings.TrimSpace(code) == "" {
		return
	}
	box := ui.Column(c).Radius(8).Clip().Background(s.well).Border(1, s.hairline)
	box.Children(func() {
		head := ui.Row(c).Height(28).Padding(0, 10).Gap(7).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(s.hairline)
		head.Children(func() {
			label := strings.ToLower(strings.TrimSpace(lang))
			if label == "" {
				label = strings.ToLower(locales.T("CODE"))
			}
			ui.Text(c, label).Font("monospace").FontSize(10.5).TextColor(s.textMuted).SingleLine()
			ui.Spacer(c)
			copyKey := "code/" + shortKey(code)
			copied := a.copiedKey == copyKey
			tip := locales.T("Copy code")
			if copied {
				tip = locales.T("Copied")
			}
			copyBtn := ui.Button(c, "").Size(20, 20).Padding(0).Radius(4).
				Background(ui.Transparent).Border(1, ui.Transparent).
				Label(tip).Tooltip(tip)
			if copyBtn.Hovered() {
				copyBtn.Background(s.ghost).Border(1, s.hairline)
			}
			copyBtn.Children(func() {
				if copied {
					ui.Icon(c, iconCheck).FontSize(10).TextColor(s.success)
					return
				}
				ui.Icon(c, iconCopy).FontSize(10).TextColor(s.textMuted)
			})
			if copyBtn.Clicked() {
				mygo.Clipboard.WriteText(code)
				a.markCopied(copyKey)
			}
		})
		ui.Text(c, code).Font("monospace").FontSize(11.5).LineHeight(1.52).
			TextColor(s.textSoft).Padding(10, 12).MaxLines(60)
	})
}

func (a *app) mdTable(c *ui.Context, s skin, table *extast.Table, source []byte, size float32, color ui.Color) {
	cols := len(table.Alignments)
	if cols == 0 {
		for row := table.FirstChild(); row != nil; row = row.NextSibling() {
			cols = max(cols, row.ChildCount())
		}
	}
	if cols == 0 {
		return
	}
	grid := ui.Grid(c).Columns(cols).Gap(1).Radius(8).Clip().
		Background(s.hairline).Border(1, s.hairline)
	grid.Children(func() {
		for row := table.FirstChild(); row != nil; row = row.NextSibling() {
			header := row.Kind() == extast.KindTableHeader
			bg := s.glass
			weight := 0
			if header {
				bg = s.glass.Mix(s.text, 0.06)
				weight = 650
			}
			for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
				cell := cell
				box := ui.Column(c).Padding(5, 8).Background(bg)
				box.Children(func() {
					runs := a.mdRuns(c, s, cell, source, size, mdRunStyle{weight: weight})
					t := ui.RichText(c, runs...).FontSize(size).LineHeight(1.45).
						TextColor(color)
					if weight > 0 {
						t.FontWeight(weight)
					}
					t.TextAlign(mdAlign(table.Alignments, cell))
				})
			}
		}
	})
}

func mdAlign(alignments []extast.Alignment, cell ast.Node) ui.Align {
	idx := 0
	for c := cell.PreviousSibling(); c != nil; c = c.PreviousSibling() {
		idx++
	}
	// The table's alignment slice is ordered by column, but the cell's
	// index is enough here: cells are appended in order.
	if idx < len(alignments) {
		switch alignments[idx] {
		case extast.AlignCenter:
			return ui.Center
		case extast.AlignRight:
			return ui.End
		}
	}
	return ui.Start
}

func mdNodeText(n ast.Node, source []byte) string {
	var b strings.Builder
	var walk func(ast.Node)
	walk = func(parent ast.Node) {
		for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
			switch n := child.(type) {
			case *ast.Text:
				b.Write(n.Segment.Value(source))
			case *ast.String:
				b.Write(n.Value)
			default:
				walk(child)
			}
		}
	}
	walk(n)
	return b.String()
}

// shortKey is a stable, short key for a piece of copied text, so the copy
// button can show its check until the same block is copied again.
func shortKey(s string) string {
	var h uint32 = 2166136261
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return fmt.Sprintf("%08x", h)
}
