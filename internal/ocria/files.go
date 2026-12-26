// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package ocria

import (
	_ "embed"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"golang.org/x/sys/cpu"
)

// The release the app reads with, at a fixed commit of its repository.
const (
	Version    = "1.5.2"
	commit     = "10a92129ae8185c0b46404e72b6130b127465824"
	Repository = "https://huggingface.co/llamaindex/OCRia-nano"

	// TermsVersion names the licence the user accepts. Its text has no version of its own: this is
	// the day of its last change in the repository.
	TermsVersion = "2026-12-10"
	// TermsURL is the licence as published, at the same commit as the files.
	TermsURL = Repository + "/blob/" + commit + "/LICENSE"
)

// License is the models' licence, unchanged. It must accompany them.
//
//go:embed LICENSE.ocria-nano.txt
var License string

// File is one file of the release.
type File struct {
	Name string
	Size int64
	Sum  string // SHA-256
}

// URL is where the file is downloaded from: LlamaIndex's repository, nobody else hosts it for the app.
func (f File) URL() string { return Repository + "/resolve/" + commit + "/" + f.Name }

// The files that reading needs. The release also has a model for tables (tablenet), which the app
// does not use.
var files = []File{
	{"det.onnx", 1841589, "d25798f552d3a8f593d569ebfe4abc0b51b4f546e77dc310dbe49148b1efc3a0"},
	{"det.meta.json", 17, "ada6b3c5de0800eb43fa81dbec714d47cd2a712a22952ef23cf38c805b27350e"},
	{"router.onnx", 159029, "daccb2e3ce3891b7cb95037ada3861e05fd288d7678d2a1e662d9483e04dd361"},
	{"rec_latin.charset.json", 5106, "28750343723775058ac5f5455bca5d23bd31a9f93d887ae70260e3ac029988d0"},
	{"rec_latin.meta.json", 36, "955ab1af09fed77c7da9449693e4a1aab79ca50c9fb258a4c431e9acec0e21dd"},
	{"rec_cjk.charset.json", 43274, "0e48eca81c1c0afa5a3e081fdf5fcbdc669e746e7e0a7f264e85ac76c496035b"},
	{"rec_cjk.meta.json", 36, "955ab1af09fed77c7da9449693e4a1aab79ca50c9fb258a4c431e9acec0e21dd"},
	{"rec_rtl.charset.json", 1876, "8ad9b8f6c1bdc17b42a2351948e84a73c487f5bed7f783bc5e8474efad126a80"},
	{"rec_rtl.meta.json", 35, "1094046ecf470064c93cf757f569691e81f664fb62fbd1cbca0cc8421dd8c488"},
	{"rec_world.charset.json", 11602, "ebfd39142cec3f267eda2b81b42966ac9b0f73841a52285770f4db40a016d689"},
	{"rec_world.meta.json", 36, "955ab1af09fed77c7da9449693e4a1aab79ca50c9fb258a4c431e9acec0e21dd"},
}

// The recognizers come twice, with the same weights as signed and as unsigned bytes. ONNX Runtime
// computes the signed ones wrong on x86 processors without the VNNI instructions (sums overflow)
// and the unsigned ones 1.75 times slower on all others, so each computer gets the one it needs.
var (
	recSigned = []File{
		{"rec_latin.onnx", 4908333, "98c4d195af6f9926c96ee0d7c87f5d0dea77f9b868ffb5cba79a616fc5483cc8"},
		{"rec_cjk.onnx", 5533963, "075fc393410aaa706f1230932e83550c20bcb86ef09f6d37711c705befa0997b"},
		{"rec_rtl.onnx", 4709843, "ea55848a6f1c75c60a5a6cd4501394bc4679ec8b9fb409f0444ea9e5b0e92fee"},
		{"rec_world.onnx", 11030166, "196a9a0da8a6503ce5ba6cab2eea6338c06b90ed1788393463cfbc677a341143"},
	}
	recUnsigned = []File{
		{"rec_latin.u8.onnx", 4908333, "298378fdc553584de1567118baae62ee8c14bca676890b7ccf25460098bae1c9"},
		{"rec_cjk.u8.onnx", 5533963, "343cec3f210499869cd7a3648efc9e096b4dc193fc529f2ca5e1b508e7c46882"},
		{"rec_rtl.u8.onnx", 4709843, "76aacac59d1d47f671fbd050cf8205ec85960dc3aede5aa663db662a43715895"},
		{"rec_world.u8.onnx", 11030166, "d0560379fced12ad3ac9a106f7ae8ea5f73367e270112a465a7982c6ec618912"},
	}
)

func unsigned() bool {
	return runtime.GOARCH == "amd64" && !cpu.X86.HasAVX512VNNI && !cpu.X86.HasAVXVNNI
}

// Files are the files this computer needs.
func Files() []File {
	if unsigned() {
		return slices.Concat(files, recUnsigned)
	}
	return slices.Concat(files, recSigned)
}

// recFile is the name of a group's recognizer on this computer.
func recFile(group string) string {
	if unsigned() {
		return "rec_" + group + ".u8.onnx"
	}
	return "rec_" + group + ".onnx"
}

// Dir is the models' folder in the app's data folder.
func Dir(data string) string { return filepath.Join(data, "ocria-nano") }

// Missing are the files dir lacks.
func Missing(dir string) []File {
	return slices.DeleteFunc(Files(), func(f File) bool {
		st, err := os.Stat(filepath.Join(dir, f.Name))
		return err == nil && st.Size() == f.Size
	})
}
