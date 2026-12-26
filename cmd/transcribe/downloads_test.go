// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDownloadServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, r.URL.Path) }))
	defer srv.Close()
	before := http.DefaultTransport
	defer func() { http.DefaultTransport = before }()
	t.Setenv("TRANSCRIBE_DOWNLOAD_URL", srv.URL)
	useDownloadServer()
	for url, want := range map[string]string{
		"https://example.org/models/a.onnx": "/example.org/models/a.onnx",
		srv.URL + "/local":                  "/local", // what runs on this computer is left alone
	} {
		res, err := http.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if string(got) != want {
			t.Errorf("%s: asked for %s, want %s", url, got, want)
		}
	}
}
