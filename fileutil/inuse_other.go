// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

//go:build !windows

package fileutil

// inUse reports whether err comes from the file being open elsewhere, which only Windows minds.
func inUse(error) bool { return false }
