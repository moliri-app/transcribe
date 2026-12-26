// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package summary

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/moliri-app/transcribe/annotate"
	"github.com/moliri-app/transcribe/export"
	"github.com/moliri-app/transcribe/fileutil"
	"github.com/moliri-app/transcribe/internal/media"
	"github.com/moliri-app/transcribe/model"
)

// Saved is a summary as it is kept: in results/<stem>/_summary.json, beside the transcript it was
// made from. It does not go into the sidecar of a shared folder (docs/sidecar.md), as older
// versions of the app would drop it there.
type Saved struct {
	Text
	// Model that wrote it, for people; Made is when (Unix seconds).
	Model string `json:"model"`
	Made  int64  `json:"made"`
	// Language it is written in ("de"), "" if not known.
	Language string `json:"language,omitempty"`
	// Of is the text it was made from (Fingerprint): with another one it is out of date.
	Of string `json:"of"`
}

func path(dataDir, stem string) string {
	return filepath.Join(media.ResultsDir(dataDir), stem, "_summary.json")
}

func removedPath(dataDir, stem string) string {
	return filepath.Join(media.ResultsDir(dataDir), stem, "_summary.removed.json")
}

// files keeps reading and writing apart: Windows refuses to replace a file while it is being read, and the
// page asks every second while a summary is made, which would then be lost.
var files sync.RWMutex

// Load reads the summary of a stem; nil if there is none.
func Load(dataDir, stem string) (*Saved, error) {
	files.RLock()
	defer files.RUnlock()
	var s Saved
	if err := fileutil.ReadJSON(path(dataDir, stem), &s); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return &s, nil
}

// Save keeps the summary of a stem in place of the one before.
func Save(dataDir, stem string, s *Saved) error {
	files.Lock()
	defer files.Unlock()
	return fileutil.WriteJSON(path(dataDir, stem), s)
}

// Remove takes the summary of a stem away; Restore can bring the last one removed back.
func Remove(dataDir, stem string) error {
	files.Lock()
	defer files.Unlock()
	return move(path(dataDir, stem), removedPath(dataDir, stem))
}

// Restore undoes Remove, unless a new summary has been made since.
func Restore(dataDir, stem string) error {
	files.Lock()
	defer files.Unlock()
	if _, err := os.Stat(path(dataDir, stem)); err == nil {
		return nil
	}
	return move(removedPath(dataDir, stem), path(dataDir, stem))
}

func move(from, to string) error {
	if err := os.Rename(from, to); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Turns are the words of a transcript with its corrections as the model reads them. Speakers
// without a name are numbered as everywhere in the app; a single one is not named at all.
func Turns(words []model.Word, ann *annotate.Annotations) []Turn {
	who := map[int]bool{}
	for _, w := range words {
		if w.Speaker != nil {
			who[*w.Speaker] = true
		}
	}
	name := func(k int) string {
		if ann != nil {
			if n := ann.Speakers[strconv.Itoa(k)].Name; n != "" {
				return n
			}
		}
		if len(who) < 2 {
			return ""
		}
		return "Speaker " + strconv.Itoa(k+1)
	}
	var out []Turn
	last := -2
	var b strings.Builder
	flush := func() {
		if len(out) > 0 {
			out[len(out)-1].Text = b.String()
		}
		b.Reset()
	}
	for _, w := range words {
		k := -1
		if w.Speaker != nil {
			k = *w.Speaker
		}
		if k != last {
			flush()
			t := Turn{}
			if k >= 0 {
				t.Speaker = name(k)
			}
			out = append(out, t)
			last = k
		} else if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(w.W)
	}
	flush()
	return out
}

// Fingerprint names a text: the same turns give the same one.
func Fingerprint(turns []Turn) string {
	h := sha256.New()
	for _, t := range turns {
		h.Write([]byte(t.Speaker + "\x00" + t.Text + "\x00"))
	}
	return hex.EncodeToString(h.Sum(nil)[:12])
}

// Language is what a text is written in ("de"), told by its commonest words or its script; "" for
// one this does not know. The transcript itself does not say: Parakeet, which recognises most
// recordings, does not name the language it heard.
func Language(turns []Turn) string {
	count := map[string]int{}
	total := 0
	for _, t := range turns {
		for _, w := range strings.Fields(t.Text) {
			total++
			w = strings.ToLower(strings.Trim(w, ".,;:!?…()\"„“”«»"))
			for _, l := range common[w] {
				count[l]++
			}
			for _, r := range w {
				switch {
				case unicode.In(r, unicode.Greek):
					count["el"] += 2
				case unicode.In(r, unicode.Hiragana, unicode.Katakana):
					count["ja"] += 5 // one "word" is a whole sentence
				case strings.ContainsRune("іїєґ", r):
					count["uk"] += 3
				case strings.ContainsRune("ыэёъ", r):
					count["ru"] += 3
				default:
					continue
				}
				break
			}
		}
	}
	best := ""
	for l, n := range count {
		if n > count[best] || n == count[best] && l < best {
			best = l
		}
	}
	if count[best]*20 < total { // the commonest words are a fifth of a text and more
		return ""
	}
	return best
}

// common are words that make up much of any text in their language, by word.
var common = func() map[string][]string {
	out := map[string][]string{}
	for l, words := range map[string]string{
		"de": "und die der das ist nicht ich wir ein eine auch auf mit es sich dem den von zu aber dass war",
		"en": "the and of to is that it you we was for with this have are be not they what but",
		"fr": "le la les et est des une dans que qui pas pour vous nous je sur avec c'est mais ce",
		"es": "el la los que y es en un una por con no para se lo como pero más está muy",
		"it": "il che è di non un una per sono con anche ma della questo mi si come più gli ho",
		"nl": "de het een en van ik is dat niet je we op te zijn maar met voor er ook wat",
		"pt": "o que não uma os para com é um eu mas isso você como mais foi muito está ele se",
		"pl": "i w nie że się na to jest z do tak jak ale co czy po od był tego już",
	} {
		for _, w := range strings.Fields(words) {
			out[w] = append(out[w], l)
		}
	}
	return out
}()

// names are the languages as the question to the model names them. In others the model keeps to
// the language it reads.
var names = map[string]string{
	"de": "German", "el": "Greek", "en": "English", "es": "Spanish", "fr": "French", "it": "Italian", "ja": "Japanese",
	"nl": "Dutch", "pl": "Polish", "pt": "Portuguese", "ru": "Russian", "uk": "Ukrainian",
}

// LanguageName is the English name of a language code, "" for one the question does not name.
func LanguageName(code string) string { return names[code] }

// words of an export around the summary, in the language the summary is written in.
type labels struct{ title, agreed, by, stale string }

var labelsIn = map[string]labels{
	"en": {"Summary", "Decisions and next steps", "Made by a language model ({model}), {date}. It may contain mistakes.", "The transcript has been changed since."},
	"de": {"Zusammenfassung", "Entscheidungen und nächste Schritte", "Erstellt von einem Sprachmodell ({model}), {date}. Die Zusammenfassung kann Fehler enthalten.", "Das Transkript wurde seitdem geändert."},
	"es": {"Resumen", "Decisiones y próximos pasos", "Creado por un modelo de lenguaje ({model}), {date}. Puede contener errores.", "La transcripción se ha modificado desde entonces."},
	"fr": {"Résumé", "Décisions et prochaines étapes", "Rédigé par un modèle de langage ({model}), {date}. Il peut contenir des erreurs.", "La transcription a été modifiée depuis."},
	"ja": {"要約", "決定事項と次のステップ", "言語モデル（{model}）が作成、{date}。誤りを含むことがあります。", "その後、文字起こしが変更されました。"},
	"uk": {"Підсумок", "Рішення та наступні кроки", "Створено мовною моделлю ({model}), {date}. Може містити помилки.", "Відтоді транскрипт було змінено."},
	"el": {"Περίληψη", "Αποφάσεις και επόμενα βήματα", "Δημιουργήθηκε από γλωσσικό μοντέλο ({model}), {date}. Μπορεί να περιέχει λάθη.", "Το κείμενο έχει αλλάξει από τότε."},
}

var dateIn = map[string]string{"en": "2 January 2006", "de": "02.01.2006", "es": "02/01/2006", "fr": "02/01/2006", "ja": "2006/01/02", "uk": "02.01.2006", "el": "02/01/2006"}

// Export is the summary as the exports of a transcript show it; stale: the text has changed since.
func (s *Saved) Export(stale bool) *export.Summary {
	lang := s.Language
	l, ok := labelsIn[lang]
	if !ok {
		lang, l = "en", labelsIn["en"]
	}
	note := strings.NewReplacer("{model}", s.Model, "{date}", time.Unix(s.Made, 0).Format(dateIn[lang])).Replace(l.by)
	if stale {
		note += " " + l.stale
	}
	return &export.Summary{Title: l.title, Overview: s.Overview, Points: s.Points, AgreedTitle: l.agreed, Agreed: s.Agreed, Note: note}
}
