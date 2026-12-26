// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package main

import (
	"net/http"
	"net/url"
	"os"
)

// useDownloadServer points everything the app fetches over https at another server if
// TRANSCRIBE_DOWNLOAD_URL names one (e2e tests): https://host/path becomes <url>/host/path. What has
// a checksum is still checked.
func useDownloadServer() {
	if u, err := url.Parse(os.Getenv("TRANSCRIBE_DOWNLOAD_URL")); err == nil && u.Host != "" {
		if u.Path == "" {
			u.Path = "/" // JoinPath would leave the slash after the host out
		}
		http.DefaultTransport = downloadServer{u, http.DefaultTransport}
	}
}

type downloadServer struct {
	at   *url.URL
	next http.RoundTripper
}

func (d downloadServer) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != "https" {
		return d.next.RoundTrip(r)
	}
	r = r.Clone(r.Context())
	r.URL = d.at.JoinPath(r.URL.Host, r.URL.Path)
	r.Host = ""
	return d.next.RoundTrip(r)
}
