// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

//go:build !windows && !darwin

package media

import (
	"os"
	"time"
)

// Birth is when the file was created on this disk; os.Stat does not say on Linux.
func Birth(os.FileInfo) time.Time { return time.Time{} }
