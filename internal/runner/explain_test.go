// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package runner

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"syscall"
	"testing"

	"github.com/moliri-app/transcribe/internal/msg"
)

func TestExplain(t *testing.T) {
	for _, c := range []struct {
		err error
		key string
	}{
		{errors.New("ffmpeg: exit status 1: Invalid data found when processing input"), "job.unreadable"},
		{fmt.Errorf("download x: %w", &url.Error{Op: "Get", Err: &net.DNSError{Name: "example.org"}}), "job.offline"},
		{fmt.Errorf("write: %w", syscall.ENOSPC), "job.diskFull"},
		{errors.New("something else"), ""},
	} {
		got := explain(c.err)
		m := msg.Of(got)
		if (m == nil) != (c.key == "") || m != nil && (m.Key != c.key || !errors.Is(got, c.err)) {
			t.Errorf("%v: %v", c.err, got)
		}
	}
}
