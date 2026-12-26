// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package setup

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/moliri-app/transcribe/fileutil"
	"github.com/moliri-app/transcribe/internal/prefs"
	"github.com/moliri-app/transcribe/models"
	"github.com/moliri-app/transcribe/ocr"
)

// PP-OCR for text recognition (OCR, engine "onnx") is not shipped either: the files of the model
// chosen in the settings (ocr.PPOCRModels, PP-OCRv6 small unless PP-OCRv5 is chosen) come on first
// use, each pinned by its checksum, and so do the recognition models of Cyrillic, Greek and Japanese
// script (ocr.PPOCRScripts) when a reading first asks for one. They run on the onnxruntime of the
// speech recognition runtime (lib/ or lib-cuda/).

// PPOCRDir holds the models.
func PPOCRDir(dataDir string) string { return filepath.Join(dataDir, "ppocr") }

const ppocrV5Base = "https://www.modelscope.cn/models/RapidAI/RapidOCR/resolve/v3.10.0/onnx/PP-OCRv5/"

// ppocrV6 is a file of PaddlePaddle's ONNX export of PP-OCRv6 on Hugging Face
// (PaddlePaddle/PP-OCRv6_<model>_onnx), at the commit that was measured.
func ppocrV6(model, commit, file string) string {
	return "https://huggingface.co/PaddlePaddle/PP-OCRv6_" + model + "_onnx/resolve/" + commit + "/" + file
}

// ppocrFiles are the files of every model the engine knows (ocr.PPOCRModels): PP-OCRv5 mobile as
// RapidOCR 3.10 publishes it, measured in Moliri (docs/ki-einsatz-skizze.md §2.5), and PP-OCRv6 as
// PaddlePaddle publishes it, measured on the OCR test set (docs/plan/paddleocr-plan.md §5.4), the
// alphabet of its recognition in the inference.yml beside it.
var ppocrFiles = map[string]tessModel{
	"ch_PP-OCRv5_det_mobile.onnx":    {ppocrV5Base + "det/ch_PP-OCRv5_det_mobile.onnx", "4d97c44a20d30a81aad087d6a396b08f786c4635742afc391f6621f5c6ae78ae"},
	"latin_PP-OCRv5_rec_mobile.onnx": {ppocrV5Base + "rec/latin_PP-OCRv5_rec_mobile.onnx", "b20bd37c168a570f583afbc8cd7925603890efbcdc000a59e22c269d160b5f5a"},

	// recognition of Cyrillic and Greek script (ocr.PPOCRScripts), RapidOCR's exports of PP-OCRv5's language
	// models, measured on the OCR test set (docs/plan/paddleocr-plan.md §5.8; Cyrillic read better with the
	// model for all Cyrillic languages than with the East Slavic one, eslav)
	"cyrillic_PP-OCRv5_rec_mobile.onnx": {ppocrV5Base + "rec/cyrillic_PP-OCRv5_rec_mobile.onnx", "90f761b4bfcce0c8c561c0cb5c887b0971d3ec01c32164bdf7374a35b0982711"},
	"el_PP-OCRv5_rec_mobile.onnx":       {ppocrV5Base + "rec/el_PP-OCRv5_rec_mobile.onnx", "b4368bccd557123c702b7549fee6cd1e94b581337d1c9b65310f109131542b7f"},

	"PP-OCRv6_tiny_det.onnx": {ppocrV6("tiny_det", "2ba1506c0380b8f0b03dd142459aac66d4421f6c", "inference.onnx"), "193bab7a04fca699a6c82e6abb5b81bdb28177f0abd4062552b04908dafb19f8"},
	"PP-OCRv6_tiny_rec.onnx": {ppocrV6("tiny_rec", "2612ab37152ae0a677521bae4e1e3d4fb4cf7c30", "inference.onnx"), "9ef676d6ed3c88256a2d92c640c44f25b0c40947e111b14b8be8f594091563e6"},
	"PP-OCRv6_tiny_rec.yml":  {ppocrV6("tiny_rec", "2612ab37152ae0a677521bae4e1e3d4fb4cf7c30", "inference.yml"), "66170210bad538e83fff3c4a3867e547d6bf20b50d64b20347c4b913f3034ea1"},

	"PP-OCRv6_small_det.onnx": {ppocrV6("small_det", "28fe5895c24fd108c19eb3e8479f4ab385fbfc62", "inference.onnx"), "d73e0058b7a8086bbd57f3d10b8bcd4ff95363f67e06e2762b5e814fe9c9410e"},
	"PP-OCRv6_small_rec.onnx": {ppocrV6("small_rec", "b8f84f0b80c529de40b4fbb3544b84fa7233a513", "inference.onnx"), "5435fd747c9e0efe15a96d0b378d5bd157e9492ed8fd80edf08f30d02fa24634"},
	"PP-OCRv6_small_rec.yml":  {ppocrV6("small_rec", "b8f84f0b80c529de40b4fbb3544b84fa7233a513", "inference.yml"), "ab078671bb49f06228eadccd34f1bb501e157f7a047095ffb943ba81512c77d1"},

	"PP-OCRv6_medium_det.onnx": {ppocrV6("medium_det", "61323801669c338b7891481ec7bac61ce31b576a", "inference.onnx"), "eb13b44b25bb36f89528b68720af8a61d9cf381176107f465db1757b65d086e1"},
	"PP-OCRv6_medium_rec.onnx": {ppocrV6("medium_rec", "50c7eacafc52fa7bcf4194e8cd08e46f8558504b", "inference.onnx"), "9c09abf0957f7968c7586464b7397b84ad2387a0497a351af40e9acc71b673ba"},
	"PP-OCRv6_medium_rec.yml":  {ppocrV6("medium_rec", "50c7eacafc52fa7bcf4194e8cd08e46f8558504b", "inference.yml"), "991b700facf5b50a7de193468207d5f4255b538dde0d312ae3b7c7a9b6873129"},

	// the page's orientation and unwarping (ocr.StraightenFiles), PaddlePaddle's ONNX exports on Hugging
	// Face, measured on the OCR test set (docs/plan/paddleocr-plan.md §5.5)
	ocr.DocOrientationFile: {"https://huggingface.co/PaddlePaddle/PP-LCNet_x1_0_doc_ori_onnx/resolve/7330ab7039123e46af2dc03154b9969aa412c61d/inference.onnx", "af9a0a4f317ff0709ce752067807f819cb15d883f8ecad89f28df1c6ee2d9c92"},
	ocr.UVDocFile:          {"https://huggingface.co/PaddlePaddle/UVDoc_onnx/resolve/3bcf535371727d11e783101f79a504c68848aae3/inference.onnx", "54cab30dc2cf347b4f3d6971c833b1c3d84f5ef17280f1f6d15796bff20e63d6"},

	// the page's regions and tables (ocr.StructureFiles), fetched the first time a reading asks for
	// structure; PaddlePaddle's ONNX exports on Hugging Face, measured on the OCR test set
	// (docs/plan/paddleocr-plan.md §5.6)
	ocr.DocLayoutFile: {"https://huggingface.co/PaddlePaddle/PP-DocLayoutV4_onnx/resolve/70eac53301e3c064b848e7c9ec89b30a6f8d65ff/inference.onnx", "88729081d05408c7435a0c8766dc62f03d655767cca220bae00742e7a0cdf49a"},
	ocr.TableFile:     {"https://huggingface.co/PaddlePaddle/SLANet_plus_onnx/resolve/7dbe640e127602bf506815e822c09758de73c482/inference.onnx", "7790c0c13ce064782c9d22ebeb16b4da8216f83d3ba576da962c106ef58386da"},
}

// ppocrSizes are the files' sizes in bytes, for the size of the package and its progress.
var ppocrSizes = map[string]int64{
	"ch_PP-OCRv5_det_mobile.onnx": 4_819_576, "latin_PP-OCRv5_rec_mobile.onnx": 7_904_513,
	"PP-OCRv6_tiny_det.onnx": 1_780_590, "PP-OCRv6_tiny_rec.onnx": 4_462_639, "PP-OCRv6_tiny_rec.yml": 55_571,
	"PP-OCRv6_small_det.onnx": 9_880_512, "PP-OCRv6_small_rec.onnx": 21_159_378, "PP-OCRv6_small_rec.yml": 150_579,
	"PP-OCRv6_medium_det.onnx": 62_032_837, "PP-OCRv6_medium_rec.onnx": 76_554_979, "PP-OCRv6_medium_rec.yml": 150_580,
	ocr.DocOrientationFile: 6_788_069, ocr.UVDocFile: 31_684_150,
}

// PPOCRModel is the model chosen in the settings (prefs.OCRModel), the default unless one is.
func PPOCRModel(dataDir string) ocr.PPOCRModel {
	m, ok := ocr.PPOCRModelOf(prefs.Load(dataDir).OCRModel)
	if !ok {
		m, _ = ocr.PPOCRModelOf("")
	}
	return m
}

// PPOCRModels are the files of the chosen model and of the corrections of photographed pages
// (ocr.StraightenFiles).
func PPOCRModels(dataDir string) []string {
	return append(PPOCRModel(dataDir).Files(), ocr.StraightenFiles...)
}

// PPOCRInstalled reports whether all files of the chosen model are in place.
func PPOCRInstalled(dataDir string) bool {
	for _, f := range PPOCRModels(dataDir) {
		if st, err := os.Stat(filepath.Join(PPOCRDir(dataDir), f)); err != nil || st.Size() == 0 {
			return false
		}
	}
	return true
}

// FetchPPOCRModel downloads one model file into PPOCRDir unless it is there.
func FetchPPOCRModel(ctx context.Context, dataDir, file string) error {
	m, ok := ppocrFiles[file]
	if !ok {
		return fmt.Errorf("no download for the PP-OCR model %q", file)
	}
	tessMu.Lock()
	defer tessMu.Unlock()
	dir := PPOCRDir(dataDir)
	path := filepath.Join(dir, file)
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	defer os.Remove(tmp)
	err := download(ctx, "ppocr", m.url, m.sum, tmp)
	if err == nil {
		err = fileutil.Rename(tmp, path)
	}
	if err != nil {
		models.Track("ppocr", "error", 0, 0, err)
		return err
	}
	if PPOCRInstalled(dataDir) {
		models.Track("ppocr", "done", 0, 0, nil)
	}
	return nil
}
