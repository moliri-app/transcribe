// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package export

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"strings"

	"github.com/moliri-app/transcribe/annotate"
)

// A .docx is a zip of XML files (ECMA-376). These are the ones Word and LibreOffice need, plus the
// styles: with named styles the look can be changed for the whole document at once.

const (
	docxHead = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
	docxNS   = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`

	docxTypes = docxHead + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>` +
		`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` +
		`<Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>` +
		`<Override PartName="/word/footer1.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.footer+xml"/>` +
		`<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>` +
		`</Types>`

	docxRels = docxHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>` +
		`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/>` +
		`</Relationships>`

	docxDocRels = docxHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>` +
		`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer" Target="footer1.xml"/>` +
		`</Relationships>`

	// Speaker is the line with name and time above a paragraph; it stays on the page of its paragraph.
	docxStyles = docxHead + `<w:styles ` + docxNS + `>` +
		`<w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:ascii="Calibri" w:hAnsi="Calibri" w:eastAsia="Calibri" w:cs="Calibri"/><w:sz w:val="22"/><w:szCs w:val="22"/></w:rPr></w:rPrDefault>` +
		`<w:pPrDefault><w:pPr><w:spacing w:after="160" w:line="276" w:lineRule="auto"/></w:pPr></w:pPrDefault></w:docDefaults>` +
		`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/><w:qFormat/></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Title"><w:name w:val="Title"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:pPr><w:spacing w:after="320" w:line="240" w:lineRule="auto"/></w:pPr><w:rPr><w:b/><w:sz w:val="36"/><w:szCs w:val="36"/></w:rPr></w:style>` +
		`<w:style w:type="paragraph" w:customStyle="1" w:styleId="Speaker"><w:name w:val="Speaker"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:pPr><w:keepNext/><w:spacing w:before="120" w:after="20"/></w:pPr><w:rPr><w:b/></w:rPr></w:style>` +
		`<w:style w:type="paragraph" w:customStyle="1" w:styleId="Sound"><w:name w:val="Sound"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:rPr><w:i/><w:color w:val="595959"/></w:rPr></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:pPr><w:keepNext/><w:spacing w:before="120" w:after="80"/><w:outlineLvl w:val="0"/></w:pPr><w:rPr><w:b/><w:sz w:val="28"/><w:szCs w:val="28"/></w:rPr></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Heading2"><w:name w:val="heading 2"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:pPr><w:keepNext/><w:spacing w:before="160" w:after="60"/><w:outlineLvl w:val="1"/></w:pPr><w:rPr><w:b/><w:sz w:val="24"/><w:szCs w:val="24"/></w:rPr></w:style>` +
		// a point of the summary: the bullet hangs before the text
		`<w:style w:type="paragraph" w:customStyle="1" w:styleId="Point"><w:name w:val="Point"/><w:basedOn w:val="Normal"/><w:qFormat/><w:pPr><w:tabs><w:tab w:val="left" w:pos="357"/></w:tabs><w:spacing w:after="80"/><w:ind w:left="357" w:hanging="357"/></w:pPr></w:style>` +
		// who made the summary, with a line below that parts it from the transcript
		`<w:style w:type="paragraph" w:customStyle="1" w:styleId="SummaryNote"><w:name w:val="Summary note"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:pPr><w:pBdr><w:bottom w:val="single" w:sz="4" w:space="10" w:color="A6A6A6"/></w:pBdr><w:spacing w:before="160" w:after="320"/></w:pPr><w:rPr><w:color w:val="595959"/><w:sz w:val="18"/><w:szCs w:val="18"/></w:rPr></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Footer"><w:name w:val="footer"/><w:basedOn w:val="Normal"/><w:pPr><w:spacing w:after="0"/><w:jc w:val="center"/></w:pPr><w:rPr><w:color w:val="595959"/><w:sz w:val="18"/></w:rPr></w:style>` +
		`<w:style w:type="character" w:customStyle="1" w:styleId="Time"><w:name w:val="Time"/><w:qFormat/><w:rPr><w:b w:val="0"/><w:color w:val="595959"/><w:sz w:val="18"/><w:szCs w:val="18"/></w:rPr></w:style>` +
		`</w:styles>`

	docxFooter = docxHead + `<w:ftr ` + docxNS + `><w:p><w:pPr><w:pStyle w:val="Footer"/></w:pPr>` +
		`<w:fldSimple w:instr=" PAGE "><w:r><w:t>1</w:t></w:r></w:fldSimple></w:p></w:ftr>`

	// A4 with 2.5 cm margins
	docxSection = `<w:sectPr><w:footerReference w:type="default" r:id="rId2"/><w:pgSz w:w="11906" w:h="16838"/>` +
		`<w:pgMar w:top="1418" w:right="1418" w:bottom="1418" w:left="1418" w:header="709" w:footer="709" w:gutter="0"/></w:sectPr>`
)

func xmlText(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s)) // a strings.Builder does not fail
	return b.String()
}

// docxRun is a piece of text, in the character style given ("" = that of its paragraph).
func docxRun(style, text string) string {
	if style != "" {
		style = `<w:rPr><w:rStyle w:val="` + style + `"/></w:rPr>`
	}
	return `<w:r>` + style + `<w:t xml:space="preserve">` + xmlText(text) + `</w:t></w:r>`
}

func docxPara(style string, runs ...string) string {
	if style != "" {
		style = `<w:pPr><w:pStyle w:val="` + style + `"/></w:pPr>`
	}
	return `<w:p>` + style + strings.Join(runs, "") + `</w:p>`
}

// ToDOCX writes a Word document: the title, then every paragraph under a line with its speaker and time.
func ToDOCX(f *Final, ann *annotate.Annotations) []byte {
	title := titleOf(f)
	var doc strings.Builder
	doc.WriteString(docxHead + `<w:document ` + docxNS + `><w:body>` + docxPara("Title", docxRun("", title)))
	if s := f.Summary; s != nil {
		list := func(points []string) {
			for _, p := range points {
				doc.WriteString(docxPara("Point", `<w:r><w:t>•</w:t></w:r><w:r><w:tab/></w:r>`, docxRun("", p)))
			}
		}
		doc.WriteString(docxPara("Heading1", docxRun("", s.Title)))
		doc.WriteString(docxPara("", docxRun("", s.Overview)))
		list(s.Points)
		if len(s.Agreed) > 0 {
			doc.WriteString(docxPara("Heading2", docxRun("", s.AgreedTitle)))
			list(s.Agreed)
		}
		doc.WriteString(docxPara("SummaryNote", docxRun("", s.Note)))
	}
	for _, b := range blocks(f, ann) {
		text := docxRun("", joined(b.sentences))
		switch {
		case b.cue:
			doc.WriteString(docxPara("Sound", docxRun("", "["+b.text+"]")))
		case b.name == "": // one voice only: the time stands before the text
			doc.WriteString(docxPara("", docxRun("Time", hms(b.start)+"  "), text))
		default:
			doc.WriteString(docxPara("Speaker", docxRun("", b.name), docxRun("Time", "  "+hms(b.start))))
			doc.WriteString(docxPara("", text))
		}
	}
	doc.WriteString(docxSection + `</w:body></w:document>`)
	core := docxHead + `<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/">` +
		`<dc:title>` + xmlText(title) + `</dc:title></cp:coreProperties>`

	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, p := range [][2]string{ // [Content_Types].xml first, as Word writes it
		{"[Content_Types].xml", docxTypes},
		{"_rels/.rels", docxRels},
		{"docProps/core.xml", core},
		{"word/document.xml", doc.String()},
		{"word/_rels/document.xml.rels", docxDocRels},
		{"word/styles.xml", docxStyles},
		{"word/footer1.xml", docxFooter},
	} {
		if w, err := z.Create(p[0]); err == nil { // writing into memory does not fail
			_, _ = w.Write([]byte(p[1]))
		}
	}
	_ = z.Close()
	return buf.Bytes()
}
