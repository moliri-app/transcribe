// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package tinyasr

import "strings"

// Pack is a model file: the languages it recognises, by the codes the rest of the app uses (as
// Whisper's), and the bytes of its download.
type Pack struct {
	Name  string // of its file
	Langs []string
	Size  int64
}

// Packs are TinyASR's models. A language in several of them comes from the first here that has it:
// English from the one the project's own benchmarks use.
var Packs = []Pack{
	{"fr-de", []string{"de", "fr"}, 32_274_593},
	{"en-ru-uk", []string{"en", "ru", "uk"}, 33_400_935},
	{"en-es-it-pt", []string{"es", "it", "pt"}, 32_201_841},
	{"nl-sv-no-da-is-af", []string{"nl", "sv", "no", "nn", "da", "is", "af"}, 38_278_216},
	{"pl-cs-sk", []string{"pl", "cs", "sk"}, 31_813_763},
	{"bg-sr-hr-bs-sl-mk", []string{"bg", "sr", "hr", "bs", "sl", "mk"}, 36_792_910},
	{"hu-fi-et", []string{"hu", "fi", "et"}, 37_774_766},
	{"lt-lv", []string{"lt", "lv"}, 36_807_639},
	{"ro-sq", []string{"ro", "sq"}, 36_809_390},
	{"el", []string{"el"}, 35_845_004},
	{"be", []string{"be"}, 36_771_925},
	{"tr-az", []string{"tr", "az"}, 31_313_496},
	{"ar", []string{"ar"}, 31_288_180},
	{"he", []string{"he"}, 37_799_563},
	{"fa", []string{"fa"}, 35_815_690},
	{"ku", []string{"ku"}, 36_787_158},
	{"ja", []string{"ja"}, 38_764_152},
	{"ko", []string{"ko"}, 37_771_646},
	{"zh", []string{"zh"}, 37_248_428},
	{"yue", []string{"yue"}, 39_728_127},
	{"vi", []string{"vi"}, 36_794_068},
	{"id-ms", []string{"id", "ms"}, 31_307_736},
	{"th-lo", []string{"th", "lo"}, 36_804_870},
	{"en-km", []string{"km"}, 30_127_841},
	{"my", []string{"my"}, 35_838_550},
	{"hi-mr-ur", []string{"hi", "mr", "ur"}, 31_845_582},
	{"bn", []string{"bn"}, 35_834_382},
	{"gu-bn-pa-si-or-as", []string{"gu", "pa", "si", "or", "as"}, 38_290_793},
	{"ta-te-kn-ml", []string{"ta", "te", "kn", "ml"}, 38_749_394},
	{"ka-hy", []string{"ka", "hy"}, 36_813_389},
	{"kk-ky", []string{"kk", "ky"}, 37_766_858},
	{"uz", []string{"uz"}, 34_192_838},
	{"tg", []string{"tg"}, 36_742_394},
	{"tk", []string{"tk"}, 36_778_359},
	{"tt-ba", []string{"tt", "ba"}, 37_754_681},
	{"mn", []string{"mn"}, 36_715_471},
	{"am", []string{"am"}, 36_730_123},
}

// codes are the languages TinyASR names otherwise than the rest of the app.
var codes = map[string]string{
	"no": "no-Bokmål", "nn": "no-Nynorsk", "zh": "zh-Hans", "uz": "uz-Latn", "ku": "ku-Kurmanji",
}

// PackOf is the model for a language; ok is false for one TinyASR does not have.
func PackOf(lang string) (p Pack, ok bool) {
	for _, p := range Packs {
		for _, l := range p.Langs {
			if l == lang {
				return p, true
			}
		}
	}
	return Pack{}, false
}

// Code is what TinyASR calls a language of the app's.
func Code(lang string) string {
	if c, ok := codes[lang]; ok {
		return c
	}
	return lang
}

// Lang is the app's name for a code of TinyASR's.
func Lang(code string) string {
	for l, c := range codes {
		if c == code {
			return l
		}
	}
	base, _, _ := strings.Cut(code, "-")
	return base
}
