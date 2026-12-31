// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

//go:build !(windows && amd64) && !(linux && (amd64 || arm64)) && !(darwin && (amd64 || arm64))

package tinyasr

var packed []byte
