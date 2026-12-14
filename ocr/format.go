// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Package ocr reads the text of images: engines behind one interface (Engine, Registry), each with
// a result in one format (Result, format 1), whatever the place it runs at (the desktop app, the
// server). The format is written down as a JSON schema in format.schema.json; Moliri checks results
// against it before it stores them.
package ocr

import (
	_ "embed"
	"fmt"
	"slices"
)

// Format is the version of the result format. It changes only when an old reader would misread a
// new result; readers refuse a format they do not know.
const Format = 1

// Schema is the JSON schema of Result (format.schema.json), the contract with Moliri.
//
//go:embed format.schema.json
var Schema []byte

// Box is [x, y, width, height] in pixels of the image that was read, so a viewer can scale it to
// any size with the page's width and height.
type Box [4]int

// Result is the machine result of reading one image.
type Result struct {
	Format   int    `json:"format"`
	Engine   string `json:"engine"`             // place, engine and version: "desktop:tesseract-5.0.0", "server:tesseract-5.3.0"
	Language string `json:"language,omitempty"` // the models used, e.g. "deu+frak2021"
	Layout   string `json:"layout,omitempty"`
	Pages    []Page `json:"pages"`
}

type Page struct {
	Width  int `json:"width"`
	Height int `json:"height"`
	// Rotation is how far the engine turned the image counter-clockwise before reading it (0, 90,
	// 180, 270): the page's text stood turned that far clockwise. Boxes stay in pixels of the image
	// as delivered.
	Rotation int `json:"rotation,omitempty"`
	// Unwarped: the engine flattened the page (photographed curled, at a slant or lying on
	// something) before reading it and mapped the boxes back, so they are approximate.
	Unwarped bool   `json:"unwarped,omitempty"`
	Lines    []Line `json:"lines"`
	// Regions are the page's blocks a layout model found, when the reading asked for structure
	// (Options.Structure), in its reading order; nil = none was asked for or found.
	Regions []Region `json:"regions,omitempty"`
	// Tables are the tables a table model read in the page's table regions, with their cells.
	Tables []Table `json:"tables,omitempty"`
}

// Region is a block of the page: text, title, table, figure, header or footer.
type Region struct {
	Kind  string `json:"kind"`
	Label string `json:"label,omitempty"` // the model's own class: paragraph_title, image, footnote …
	BBox  Box    `json:"bbox"`
	// Order is the region's place in reading order, from 1; 0 = outside it (figures, running heads,
	// page numbers, footers).
	Order int      `json:"order,omitempty"`
	Lines []int    `json:"lines,omitempty"` // indices of the page's lines in it
	P     *float64 `json:"p,omitempty"`     // the model's confidence 0–1
	By    string   `json:"by,omitempty"`    // what decided: "model:pp-doclayoutv4"
}

// Table is a table with its grid: Rows and Cols count it, the cells cover it (a cell spanning
// several rows or columns once).
type Table struct {
	BBox   Box `json:"bbox"`
	Region int `json:"region"` // index of its region in Page.Regions
	Rows   int `json:"rows"`
	Cols   int `json:"cols"`
	// HeaderRows counts the rows of column names at its top, as the model sees them.
	HeaderRows int      `json:"header_rows,omitempty"`
	Cells      []Cell   `json:"cells"`
	P          *float64 `json:"p,omitempty"`  // the model's confidence 0–1 in the table's structure
	By         string   `json:"by,omitempty"` // what decided: "model:slanet-plus"
}

// Cell is one cell of a table, from row 0 and column 0 at the top left; its text is that of the
// words whose middle lies in it.
type Cell struct {
	Row     int      `json:"row"`
	Col     int      `json:"col"`
	RowSpan int      `json:"rowspan,omitempty"` // left out = 1
	ColSpan int      `json:"colspan,omitempty"` // left out = 1
	BBox    Box      `json:"bbox,omitzero"`
	Text    string   `json:"text"`
	Words   [][2]int `json:"words,omitempty"` // [line, word] of each word in it, indices into the page
	P       *float64 `json:"p,omitempty"`
}

// Line is one line of text in reading order. Engines that locate text give its box; engines that
// give no words with confidence may give it for the line (P).
type Line struct {
	BBox  Box      `json:"bbox,omitzero"`
	Para  int      `json:"para"` // paragraph of the page (0, 1, …): lines of one paragraph belong together
	Text  string   `json:"text"`
	P     *float64 `json:"p,omitempty"` // confidence 0–1 of the whole line, when the words have none
	Words []Word   `json:"words,omitempty"`
}

// Word is one word of a line. An engine without word boxes leaves BBox zero (left out in JSON);
// the editor then marks the line instead of the word. An engine without confidence (Windows OCR)
// leaves P nil; readers take such a word as certain.
type Word struct {
	W    string   `json:"w"`
	BBox Box      `json:"bbox,omitzero"`
	P    *float64 `json:"p,omitempty"` // confidence 0–1
}

// Words counts the words of all pages.
func (r *Result) Words() int {
	n := 0
	for _, p := range r.Pages {
		for _, l := range p.Lines {
			n += len(l.Words)
		}
	}
	return n
}

// Text is the text of all pages, one line per line, pages separated by an empty line.
func (r *Result) Text() string {
	s := ""
	for i, p := range r.Pages {
		if i > 0 {
			s += "\n"
		}
		for _, l := range p.Lines {
			s += l.Text + "\n"
		}
	}
	return s
}

// Check reports what makes a result break the contract of format.schema.json, so an engine's bug
// shows here and not in Moliri. Nil = the result is fine.
func (r *Result) Check() error {
	if r.Format != Format {
		return fmt.Errorf("format %d, want %d", r.Format, Format)
	}
	if r.Engine == "" {
		return fmt.Errorf("engine is empty")
	}
	if r.Pages == nil {
		return fmt.Errorf("pages is missing")
	}
	box := func(b Box, where string) error {
		if b != (Box{}) && (b[0] < 0 || b[1] < 0 || b[2] < 0 || b[3] < 0) {
			return fmt.Errorf("%s: negative box %v", where, b)
		}
		return nil
	}
	for pi, p := range r.Pages {
		if p.Width <= 0 || p.Height <= 0 {
			return fmt.Errorf("page %d: size %d×%d", pi, p.Width, p.Height)
		}
		if p.Lines == nil {
			return fmt.Errorf("page %d: lines is missing", pi)
		}
		if p.Rotation%90 != 0 || p.Rotation < 0 || p.Rotation >= 360 {
			return fmt.Errorf("page %d: rotation %d", pi, p.Rotation)
		}
		if err := checkStructure(p, pi, box); err != nil {
			return err
		}
		for li, l := range p.Lines {
			where := fmt.Sprintf("page %d line %d", pi, li)
			if l.Para < 0 {
				return fmt.Errorf("%s: para %d", where, l.Para)
			}
			if l.P != nil && (*l.P < 0 || *l.P > 1) {
				return fmt.Errorf("%s: p %v", where, *l.P)
			}
			if err := box(l.BBox, where); err != nil {
				return err
			}
			for wi, w := range l.Words {
				where := fmt.Sprintf("%s word %d", where, wi)
				if w.W == "" {
					return fmt.Errorf("%s: empty", where)
				}
				if w.P != nil && (*w.P < 0 || *w.P > 1) {
					return fmt.Errorf("%s: p %v", where, *w.P)
				}
				if err := box(w.BBox, where); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// RegionKinds are the kinds of Region.
var RegionKinds = []string{"text", "title", "table", "figure", "header", "footer"}

// checkStructure checks a page's regions and tables.
func checkStructure(p Page, pi int, box func(Box, string) error) error {
	conf := func(c *float64, where string) error {
		if c != nil && (*c < 0 || *c > 1) {
			return fmt.Errorf("%s: p %v", where, *c)
		}
		return nil
	}
	for ri, r := range p.Regions {
		where := fmt.Sprintf("page %d region %d", pi, ri)
		if !slices.Contains(RegionKinds, r.Kind) {
			return fmt.Errorf("%s: kind %q", where, r.Kind)
		}
		if r.Order < 0 {
			return fmt.Errorf("%s: order %d", where, r.Order)
		}
		for _, li := range r.Lines {
			if li < 0 || li >= len(p.Lines) {
				return fmt.Errorf("%s: line %d of %d", where, li, len(p.Lines))
			}
		}
		if err := conf(r.P, where); err != nil {
			return err
		}
		if err := box(r.BBox, where); err != nil {
			return err
		}
	}
	for ti, t := range p.Tables {
		where := fmt.Sprintf("page %d table %d", pi, ti)
		if t.Rows < 1 || t.Cols < 1 {
			return fmt.Errorf("%s: %d×%d", where, t.Rows, t.Cols)
		}
		if t.Region < 0 || t.Region >= len(p.Regions) {
			return fmt.Errorf("%s: region %d of %d", where, t.Region, len(p.Regions))
		}
		if err := conf(t.P, where); err != nil {
			return err
		}
		if err := box(t.BBox, where); err != nil {
			return err
		}
		for ci, c := range t.Cells {
			where := fmt.Sprintf("%s cell %d", where, ci)
			if c.Row < 0 || c.Col < 0 || c.Row+max(c.RowSpan, 1) > t.Rows || c.Col+max(c.ColSpan, 1) > t.Cols ||
				c.RowSpan < 0 || c.ColSpan < 0 {
				return fmt.Errorf("%s: row %d+%d, col %d+%d of %d×%d", where, c.Row, c.RowSpan, c.Col, c.ColSpan, t.Rows, t.Cols)
			}
			for _, w := range c.Words {
				if w[0] < 0 || w[0] >= len(p.Lines) || w[1] < 0 || w[1] >= len(p.Lines[w[0]].Words) {
					return fmt.Errorf("%s: word %v", where, w)
				}
			}
			if err := conf(c.P, where); err != nil {
				return err
			}
			if err := box(c.BBox, where); err != nil {
				return err
			}
		}
	}
	return nil
}
