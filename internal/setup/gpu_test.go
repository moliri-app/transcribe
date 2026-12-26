// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package setup

import "testing"

func TestCudaOfDriver(t *testing.T) {
	for driver, want := range map[string]int{"596.08": 13, "580.65.06": 13, "572.16": 12, "528.24": 12, "472.12": 11, "": 12} {
		if got := cudaOfDriver(driver); got != want {
			t.Errorf("driver %q runs CUDA %d, want %d", driver, got, want)
		}
	}
}
