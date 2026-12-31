// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package export

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"regexp"
	"strings"
	"testing"

	"github.com/moliri-app/transcribe/annotate"
)

func fixture() *Final {
	w := func(s string, a, b float64, spk int) annotate.Word {
		return annotate.Word{"w": s, "start": a, "end": b, "speaker": float64(spk)}
	}
	f := &Final{Speakers: map[string]struct {
		Name string `json:"name"`
	}{"0": {"Anna"}, "1": {"Ben"}}}
	f.Segments = []struct {
		Words []annotate.Word `json:"words"`
	}{
		{Words: []annotate.Word{w("Hallo", 0, 1, 0), w("Welt.", 1, 2, 0)}},
		{Words: []annotate.Word{w("Guten", 4, 5, 1), w("Tag.", 5, 6, 1)}},
	}
	return f
}

func TestFormats(t *testing.T) {
	ann := &annotate.Annotations{Speakers: map[string]annotate.SpeakerAnn{}}
	txt := ToTXT(fixture(), ann)
	if !strings.Contains(txt, "Hallo Welt.") || !strings.Contains(txt, "Anna") {
		t.Errorf("txt: %q", txt)
	}
	vtt := ToVTT(fixture(), ann)
	if !strings.HasPrefix(vtt, "WEBVTT") || !strings.Contains(vtt, "<v Anna>") {
		t.Errorf("vtt: %q", vtt)
	}
	html := ToHTML(fixture(), ann, "x.mp4")
	if !strings.Contains(html, `name="audio_source"`) || !strings.Contains(html, "ts_0_") {
		t.Errorf("html missing anchors")
	}
}

func TestAnnotationOverlay(t *testing.T) {
	ann := &annotate.Annotations{
		Speakers: map[string]annotate.SpeakerAnn{"1": {Name: "Berta"}},
		Edits:    []annotate.EditAnn{{Start: 4, End: 6, Text: "Servus", Mode: "replace"}},
	}
	txt := ToTXT(fixture(), ann)
	if !strings.Contains(txt, "Berta") || !strings.Contains(txt, "Servus") || strings.Contains(txt, "Guten") {
		t.Errorf("overlay not applied: %q", txt)
	}
}

func TestClipsTXT(t *testing.T) {
	ann := &annotate.Annotations{Speakers: map[string]annotate.SpeakerAnn{}}
	txt := ClipsTXT(fixture(), ann, []annotate.Clip{{Start: 3.5, End: 6, Title: "Begrüßung", Tags: []string{"Anfang", "Ben"}}})
	if !strings.Contains(txt, "1. Begrüßung") || !strings.Contains(txt, "Schlagworte: Anfang, Ben") ||
		!strings.Contains(txt, "Ben: [00:00:04] Guten Tag.") || strings.Contains(txt, "Hallo") {
		t.Errorf("clip text: %q", txt)
	}
}

func TestSubRip(t *testing.T) {
	f := fixture()
	f.Segments[1].Words = append(f.Segments[1].Words, annotate.Word{"w": "A --> B.", "start": 20.0, "end": 21.5, "speaker": 1.0})
	want := "1\n00:00:00,000 --> 00:00:02,000\nAnna: Hallo Welt.\n\n" +
		"2\n00:00:04,000 --> 00:00:06,000\nBerta: Servus Tag.\n\n" +
		"3\n00:00:20,000 --> 00:00:21,500\nA → B.\n\n" // Berta goes on: no name again
	ann := &annotate.Annotations{
		Speakers: map[string]annotate.SpeakerAnn{"1": {Name: "Berta"}},
		Edits:    []annotate.EditAnn{{Start: 4, End: 5, Text: "Servus", Mode: "replace"}},
	}
	if srt := ToSRT(f, ann); srt != want {
		t.Errorf("srt: %q\nwant %q", srt, want)
	}
}

func TestMarkdown(t *testing.T) {
	f := fixture()
	f.Audio = "a_b.mp3"
	f.Segments[0].Words[0]["w"] = "*Hallo*"
	want := "# a\\_b\n\n**Anna:** [00:00:00] \\*Hallo\\* Welt.\n\n**Ben:** [00:00:04] Guten Tag.\n"
	if md := ToMD(f, &annotate.Annotations{}); md != want {
		t.Errorf("md: %q\nwant %q", md, want)
	}
}

// docxFiles unpacks a .docx and checks that every part is well-formed XML.
func docxFiles(t *testing.T, b []byte) map[string]string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		p, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		for d := xml.NewDecoder(bytes.NewReader(p)); ; {
			if _, err := d.Token(); err == io.EOF {
				break
			} else if err != nil {
				t.Fatalf("%s: %v", f.Name, err)
			}
		}
		out[f.Name] = string(p)
	}
	return out
}

func TestWord(t *testing.T) {
	f := fixture()
	f.Audio = "Müller & Söhne.mp3"
	ann := &annotate.Annotations{
		Speakers: map[string]annotate.SpeakerAnn{"1": {Name: "Berta <B>"}},
		Edits:    []annotate.EditAnn{{Start: 4, End: 6, Text: "Servus\x01 & hallo", Mode: "replace"}},
	}
	b, ctype, err := Render("docx", f, ann, "")
	if err != nil || !strings.Contains(ctype, "wordprocessingml") {
		t.Fatal(ctype, err)
	}
	files := docxFiles(t, b)
	doc := files["word/document.xml"]
	for _, want := range []string{"Müller &amp; Söhne", "Hallo Welt.", ">Anna<", "Berta &lt;B&gt;", "Servus", "&amp; hallo", "00:00:04"} {
		if !strings.Contains(doc, want) {
			t.Errorf("document.xml lacks %q: %s", want, doc)
		}
	}
	if strings.Contains(doc, "Guten") || strings.Contains(doc, "\x01") {
		t.Errorf("correction not applied or control character left: %s", doc)
	}
	if !strings.Contains(files["docProps/core.xml"], "Müller &amp; Söhne") {
		t.Error("title missing in the properties")
	}
	for _, part := range []string{"[Content_Types].xml", "_rels/.rels", "word/_rels/document.xml.rels", "word/styles.xml", "word/footer1.xml"} {
		if files[part] == "" {
			t.Errorf("%s missing", part)
		}
	}
}

// The summary stands before the text in every format that is read, and never among subtitles, which
// players show at a time.
func TestSummary(t *testing.T) {
	f := fixture()
	f.Audio = "a.mp3"
	f.Summary = &Summary{Title: "Summary", Overview: "Anna & Ben greet.", Points: []string{"One <1>", "Two"},
		AgreedTitle: "Decisions", Agreed: []string{"Ben writes."}, Note: "Written by M"}
	order := func(format, text string, want ...string) {
		t.Helper()
		for at := 0; len(want) > 0; want = want[1:] {
			i := strings.Index(text[at:], want[0])
			if i < 0 {
				t.Errorf("%s: %q missing or out of order: %s", format, want[0], text)
				return
			}
			at += i
		}
	}
	render := func(format string) string {
		t.Helper()
		b, _, err := Render(format, f, &annotate.Annotations{}, "")
		if err != nil {
			t.Fatal(format, err)
		}
		if format == "docx" {
			return docxFiles(t, b)["word/document.xml"]
		}
		return string(b)
	}
	order("txt", render("txt"), "Summary\n", "Anna & Ben greet.", "- One <1>", "- Two", "Decisions\n", "- Ben writes.", "(Written by M)", "Hallo Welt.")
	order("md", render("md"), "## Summary\n\nAnna", "- Two\n\n### Decisions\n\n- Ben writes.", "*Written by M*", "Hallo Welt.")
	order("html", render("html"), "Anna &amp; Ben greet.", "One &lt;1&gt;", "Decisions", "Written by M", "Hallo")
	order("docx", render("docx"), "Heading1", "Anna &amp; Ben greet.", "One &lt;1&gt;", "Heading2", "Ben writes.", "Written by M", "Hallo Welt.")
	for _, format := range []string{"srt", "vtt"} {
		if s := render(format); strings.Contains(s, "Decisions") {
			t.Errorf("%s has the summary: %s", format, s)
		}
	}
}

func TestEmptyTranscript(t *testing.T) {
	for name := range Formats {
		if b, _, err := Render(name, &Final{}, nil, ""); err != nil || name != "srt" && len(b) == 0 {
			t.Errorf("%s: %d bytes, %v", name, len(b), err)
		}
	}
}

// Japanese and Chinese stand without spaces between their phrases in every format, a Latin word
// within keeps its own, and the ends of their sentences cut paragraphs and subtitles.
func TestScriptsWithoutSpaces(t *testing.T) {
	ann := &annotate.Annotations{Speakers: map[string]annotate.SpeakerAnn{}}
	for _, c := range []struct {
		words      []string
		one, two   string // the paragraphs: a pause of three seconds stands between them
		first, sub string // sentences in HTML; the first subtitle
	}{
		{[]string{"お母と二人で、", "暮らしました。", "これは", "iPhone", "です。", "そう。"},
			"お母と二人で、暮らしました。これは iPhone です。", "そう。", ">これは iPhone です。</a>", "お母と二人で、暮らしました。これは iPhone です。"},
		{[]string{"我和妈妈，", "住在一起。", "你好吗？", "我们", "走吧！", "好。"},
			"我和妈妈，住在一起。你好吗？我们走吧！", "好。", ">你好吗？</a>", "我和妈妈，住在一起。你好吗？我们走吧！"},
	} {
		f := &Final{Audio: "x.mp3"}
		f.Segments = append(f.Segments, struct {
			Words []annotate.Word `json:"words"`
		}{})
		for i, w := range c.words {
			at := float64(i)
			if i == len(c.words)-1 {
				at += 3
			}
			f.Segments[0].Words = append(f.Segments[0].Words, annotate.Word{"w": w, "start": at, "end": at + 1, "speaker": 0.0})
		}
		for format := range Formats {
			b, _, err := Render(format, f, ann, "")
			if err != nil {
				t.Fatal(err)
			}
			text := string(b)
			switch format {
			case "docx":
				text = docxFiles(t, b)["word/document.xml"]
			case "html":
				if !strings.Contains(text, c.first) {
					t.Errorf("html: %q not in %s", c.first, text)
				}
				text = regexp.MustCompile("<[^>]*>").ReplaceAllString(text, "")
			}
			if !strings.Contains(text, c.one) || !strings.Contains(text, c.two) || strings.Contains(text, c.one+c.two) || strings.Contains(text, c.one+" "+c.two) {
				t.Errorf("%s: %s", format, text)
			}
		}
		if s := subtitles(f, ann); len(s) != 2 || s[0].text != c.sub {
			t.Errorf("subtitles: %+v", s)
		}
	}
}

// A paragraph of phrases ends after about as much text as one of words.
func TestLongParagraphOfPhrases(t *testing.T) {
	f := &Final{}
	f.Segments = append(f.Segments, struct {
		Words []annotate.Word `json:"words"`
	}{})
	for i := range 60 {
		f.Segments[0].Words = append(f.Segments[0].Words, annotate.Word{"w": "お母と二人で。", "start": float64(i), "end": float64(i) + 1})
	}
	bs := blocks(f, &annotate.Annotations{})
	if len(bs) != 3 || len(bs[0].sentences) != 27 { // three words each
		t.Errorf("%d paragraphs, the first of %d sentences", len(bs), len(bs[0].sentences))
	}
}
