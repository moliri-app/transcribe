// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package fileutil

import (
	"errors"
	"syscall"
)

const errorSharingViolation = syscall.Errno(32)

// inUse reports whether err may come from the file being open elsewhere: Windows says "access
// denied" for one that is to be replaced, "sharing violation" for one that is to be moved or deleted.
func inUse(err error) bool {
	return errors.Is(err, syscall.ERROR_ACCESS_DENIED) || errors.Is(err, errorSharingViolation)
}
