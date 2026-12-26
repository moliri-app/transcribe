// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package ocrapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/moliri-app/transcribe/ocr"
)

// OCRia 1.7, LlamaIndex's large text recognition model, reads in their service LlamaParse
// (developers.llamaindex.ai/llamaparse). Unlike the other services it takes no prompt: the image is
// uploaded, a job reads it, and the result comes as a file of items with a box for every line and
// word. LlamaParse has no name for the model: its tiers read with the two sizes of OCRia 1.7
// (llamaindex.ai/blog/introducing-ocria-1-7), at the version fixed here.
const (
	ocria2B = "ocria-1.7-2b"
	ocria4B = "ocria-1.7-4b"

	parseVersion = "2026-12-15"

	// parseTerms is the version of what the app says before the first use of the service (what it
	// costs, where the image goes, how long it stays there). Raise it when that changes: the user
	// is then asked again.
	parseTerms = "2026-12-26"

	// parseSide is the longest side of the image sent. A page costs the same at any size.
	parseSide = 3000
)

// parseTiers are the tiers that read with the models.
var parseTiers = map[string]string{ocria2B: "cost_effective", ocria4B: "agentic"}

// parsePoll is the time between two looks at a job.
var parsePoll = 1500 * time.Millisecond

// readParse reads the image at path with LlamaParse.
func readParse(ctx context.Context, c Config, path string, o ocr.Options, timeout time.Duration) (*ocr.Result, error) {
	tier, ok := parseTiers[c.Model]
	if !ok {
		return nil, &ServiceError{Kind: KindModel, Label: c.Label(), URL: c.URL, Model: c.Model}
	}
	img, err := PrepareImage(path, parseSide)
	if err != nil {
		return nil, err
	}
	tctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	p := parser{c, timeout}
	rows, err := p.run(tctx, tier, img.Data)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err() // the caller went away
		}
		return nil, err
	}
	page := ocr.Page{Width: img.Size.Width, Height: img.Size.Height, Lines: []ocr.Line{}}
	for _, r := range rows {
		if !r.Success {
			return nil, &ServiceError{Kind: KindServer, Status: http.StatusOK, Label: c.Label(), URL: c.URL, Detail: r.Error}
		}
		r.addTo(&page)
	}
	return &ocr.Result{Engine: EngineName(c.Model), Language: o.Languages, Layout: o.Layout, Pages: []ocr.Page{page}}, nil
}

type parser struct {
	c       Config
	timeout time.Duration
}

// parseJob is a job as its creation (at the top) and its state (in job) tell it.
type parseJob struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Error  string `json:"error_message"`
}

// run uploads the image, waits for the job and fetches what it read.
func (p parser) run(ctx context.Context, tier string, jpeg []byte) ([]parsedPage, error) {
	conf, _ := json.Marshal(map[string]any{
		"tier": tier, "version": parseVersion,
		"output_options": map[string]any{"granular_bboxes": []string{"word", "line", "cell"}},
	})
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	_ = w.WriteField("configuration", string(conf))
	// the image's own name stays here
	f, _ := w.CreateFormFile("file", "image.jpg")
	_, _ = f.Write(jpeg)
	_ = w.Close()
	var job parseJob
	if err := p.call(ctx, http.MethodPost, p.c.base()+"/api/v2/parse/upload", w.FormDataContentType(), &form, &job); err != nil {
		return nil, err
	}
	if job.ID == "" {
		return nil, &ServiceError{Kind: KindEndpoint, Label: p.c.Label(), URL: p.c.URL}
	}
	for {
		var state struct {
			Job   parseJob `json:"job"`
			Files map[string]struct {
				URL string `json:"presigned_url"`
			} `json:"result_content_metadata"`
		}
		if err := p.call(ctx, http.MethodGet, p.c.base()+"/api/v2/parse/"+url.PathEscape(job.ID)+"?expand=items", "", nil, &state); err != nil {
			return nil, err
		}
		switch state.Job.Status {
		case "COMPLETED":
			from := state.Files["grounded_items"].URL
			if from == "" {
				return nil, &ServiceError{Kind: KindServer, Status: http.StatusOK, Label: p.c.Label(), URL: p.c.URL, Detail: "no grounded_items"}
			}
			return p.pages(ctx, from)
		case "FAILED", "CANCELLED":
			return nil, &ServiceError{Kind: KindServer, Status: http.StatusOK, Label: p.c.Label(), URL: p.c.URL,
				Detail: strings.TrimSpace(state.Job.Status + " " + state.Job.Error)}
		}
		select {
		case <-ctx.Done():
			return nil, p.failed(ctx.Err())
		case <-time.After(parsePoll):
		}
	}
}

func (p parser) failed(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return &ServiceError{Kind: KindTimeout, Label: p.c.Label(), Detail: fmt.Sprintf("%.0f s", p.timeout.Seconds())}
	}
	return &ServiceError{Kind: KindUnreachable, Label: p.c.Label(), URL: p.c.URL, Detail: err.Error()}
}

func (p parser) call(ctx context.Context, method, address, contentType string, body io.Reader, to any) error {
	req, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return &ServiceError{Kind: KindEndpoint, Label: p.c.Label(), URL: p.c.URL, Detail: err.Error()}
	}
	req.Header.Set("Authorization", "Bearer "+p.c.Key)
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	raw, status, err := p.do(req)
	if err != nil {
		return err
	}
	if status/100 == 2 && json.Unmarshal(raw, to) == nil {
		return nil
	}
	var decoded map[string]any
	_ = json.Unmarshal(raw, &decoded)
	detail := providerMessage(decoded, raw)
	kind := errorKind(status, detail, decoded)
	switch {
	case status == http.StatusPaymentRequired: // the credits are used up
		kind = KindRateLimit
	case status/100 == 2:
		kind = KindEndpoint
	}
	return &ServiceError{Kind: kind, Status: status, Label: p.c.Label(), URL: p.c.URL, Model: p.c.Model, Detail: detail}
}

func (p parser) do(req *http.Request) ([]byte, int, error) {
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, 0, p.failed(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, 0, p.failed(err)
	}
	return raw, resp.StatusCode, nil
}

// pages fetches the result, a line of JSON for each page, from the address the service gives for
// it: another host, which must not get the key.
func (p parser) pages(ctx context.Context, address string) ([]parsedPage, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, p.failed(err)
	}
	raw, status, err := p.do(req)
	if err != nil {
		return nil, err
	}
	bad := func(detail string) error {
		return &ServiceError{Kind: KindServer, Status: status, Label: p.c.Label(), URL: p.c.URL, Detail: detail}
	}
	if status != http.StatusOK {
		return nil, bad("result file")
	}
	var out []parsedPage
	for _, l := range bytes.Split(raw, []byte("\n")) {
		if len(bytes.TrimSpace(l)) == 0 {
			continue
		}
		var r parsedPage
		if err := json.Unmarshal(l, &r); err != nil {
			return nil, bad(err.Error())
		}
		out = append(out, r)
	}
	return out, nil
}

// ---- what the service read ----

type parsedPage struct {
	Success bool         `json:"success"`
	Error   string       `json:"error"`
	Width   float64      `json:"page_width"` // the frame of the boxes
	Height  float64      `json:"page_height"`
	Items   []parsedItem `json:"items"`
	// Rest are words found on the page that no item holds.
	Rest []struct {
		Text string    `json:"text"`
		Box  parsedBox `json:"bbox"`
	} `json:"extraction_words"`
}

type parsedItem struct {
	Type      string       `json:"type"`
	MD        string       `json:"md"`
	Caption   string       `json:"caption"`
	Boxes     []parsedBox  `json:"bbox"`
	Items     []parsedItem `json:"items"`
	Grounding *struct {
		Source string          `json:"source"`
		Lines  []parsedLine    `json:"lines"`
		Rows   [][]*parsedCell `json:"rows"`
	} `json:"grounding"`
}

type parsedLine struct {
	Span  [2]int     `json:"span"` // bytes of the item's text
	Box   *parsedBox `json:"bbox"`
	Words []struct {
		Span [2]int     `json:"span"`
		Box  *parsedBox `json:"bbox"`
	} `json:"words"`
}

type parsedCell struct {
	parsedLine
	Lines []parsedLine `json:"lines"`
}

// parsedBox is a rectangle turned clockwise by R degrees about its middle.
type parsedBox struct {
	X, Y, W, H, R float64
}

// addTo adds the page's text to p, whose size is the image's.
func (r parsedPage) addTo(p *ocr.Page) {
	box := func(b *parsedBox) ocr.Box {
		if b == nil || r.Width <= 0 || r.Height <= 0 {
			return ocr.Box{}
		}
		sin, cos := math.Sincos(b.R * math.Pi / 180)
		w, h := math.Abs(b.W*cos)+math.Abs(b.H*sin), math.Abs(b.W*sin)+math.Abs(b.H*cos)
		fx, fy := float64(p.Width)/r.Width, float64(p.Height)/r.Height
		at := func(v float64, top int) int { return min(max(int(math.Round(v)), 0), top) }
		x0, y0 := at((b.X+(b.W-w)/2)*fx, p.Width-1), at((b.Y+(b.H-h)/2)*fy, p.Height-1)
		x1, y1 := at((b.X+(b.W+w)/2)*fx, p.Width), at((b.Y+(b.H+h)/2)*fy, p.Height)
		return ocr.Box{x0, y0, max(x1-x0, 1), max(y1-y0, 1)}
	}
	para := 0
	add := func(lines ...ocr.Line) {
		for _, l := range lines {
			if l.Text != "" {
				l.Para = para
				p.Lines = append(p.Lines, l)
			}
		}
	}
	var item func(it parsedItem)
	item = func(it parsedItem) {
		before := len(p.Lines)
		switch g := it.Grounding; {
		case g != nil && len(g.Rows) > 0:
			for _, row := range g.Rows {
				add(tableRow(row, it.MD, box)...)
			}
		case g != nil && len(g.Lines) > 0:
			text := it.MD
			if g.Source == "caption" {
				text = it.Caption
			}
			for _, l := range g.Lines {
				add(l.line(text, box))
			}
		case len(it.Items) == 0 && it.Type != "image":
			// text without places: its lines, all in the item's box
			var b *parsedBox
			if len(it.Boxes) > 0 {
				b = &it.Boxes[0]
			}
			for _, s := range strings.Split(it.MD, "\n") {
				add(ocr.Line{Text: plain(s), BBox: box(b)})
			}
		}
		if len(p.Lines) > before {
			para++
		}
		for _, x := range it.Items {
			item(x)
		}
	}
	for _, it := range r.Items {
		item(it)
	}
	if len(p.Lines) == 0 { // a picture with some words in it
		var pieces []ocr.Line
		for _, w := range r.Rest {
			if t := plain(w.Text); t != "" {
				b := box(&w.Box)
				pieces = append(pieces, ocr.Line{BBox: b, Words: []ocr.Word{{W: t, BBox: b}}})
			}
		}
		p.Lines = append(p.Lines, ocr.JoinRows(pieces)...)
	}
}

func (l parsedLine) line(md string, box func(*parsedBox) ocr.Box) ocr.Line {
	out := ocr.Line{Text: plain(cut(md, l.Span)), BBox: box(l.Box)}
	var words []ocr.Word
	var texts []string
	for _, w := range l.Words {
		if t := plain(cut(md, w.Span)); t != "" {
			words, texts = append(words, ocr.Word{W: t, BBox: box(w.Box)}), append(texts, t)
		}
	}
	if strings.Join(texts, " ") == out.Text { // else some of the line has no word of its own
		out.Words = words
	}
	return out
}

// tableRow are the lines of a table's row: one, with the cells side by side, or as many as its
// highest cell has.
func tableRow(row []*parsedCell, md string, box func(*parsedBox) ocr.Box) []ocr.Line {
	var pieces []ocr.Line
	for _, c := range row {
		if c == nil {
			continue
		}
		lines := c.Lines
		if len(lines) == 0 {
			lines = []parsedLine{c.parsedLine}
		}
		for _, l := range lines {
			x := l.line(md, box)
			if x.Text == "" {
				continue
			}
			if len(x.Words) == 0 {
				for _, w := range strings.Fields(x.Text) {
					x.Words = append(x.Words, ocr.Word{W: w, BBox: x.BBox})
				}
			}
			pieces = append(pieces, x)
		}
	}
	return ocr.JoinRows(pieces)
}

// cut is the part of s a span of bytes names.
func cut(s string, span [2]int) string {
	a, b := min(max(span[0], 0), len(s)), min(max(span[1], 0), len(s))
	if b <= a {
		return ""
	}
	return strings.ToValidUTF8(s[a:b], "")
}

var (
	mdStart = regexp.MustCompile(`^\s*(#{1,6}\s+|>\s+|[*+-]\s+)`)
	mdMarks = regexp.MustCompile("\\*\\*|__|~~|`")
	mdOne   = regexp.MustCompile(`(^|[\s(„"'])[*_]([^*_\s](?:[^*_]*[^*_\s])?)[*_]($|[\s).,;:!?“"'])`)
	mdEsc   = regexp.MustCompile(`\\([\\*_#\[\]()|~<>` + "`" + `+.!-])`)
)

// plain is a line of the service's Markdown as it stands on the page: without headings' and lists'
// marks, emphasis, tags and escapes.
func plain(s string) string {
	s = mdStart.ReplaceAllString(s, "")
	s = mdMarks.ReplaceAllString(s, "")
	s = mdOne.ReplaceAllString(s, "$1$2$3")
	s = mdEsc.ReplaceAllString(s, "$1")
	s = html.UnescapeString(tags.ReplaceAllString(s, " "))
	return strings.Join(strings.Fields(s), " ")
}
