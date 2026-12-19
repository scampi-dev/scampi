// SPDX-License-Identifier: GPL-3.0-only

package posix_test

import (
	"slices"
	"testing"

	"scampi.dev/scampi/internal/target/posix"
)

// musl's getent (Alpine) drops the trailing ':' of a group with no members.
func Test_ParseGroupLine_AcceptsMissingMemberField(t *testing.T) {
	cases := []struct {
		line    string
		gid     int
		members []string
	}{
		{"plain:x:2002", 2002, nil},
		{"plain:x:2002:", 2002, nil},
		{"deploy:x:2000:app,web", 2000, []string{"app", "web"}},
	}
	for _, tc := range cases {
		got, err := posix.ParseGroupLine(tc.line)
		if err != nil {
			t.Errorf("%q: unexpected error: %v", tc.line, err)
			continue
		}
		if got.GID != tc.gid || !slices.Equal(got.Members, tc.members) {
			t.Errorf("%q: got gid %d, members %v; want %d, %v", tc.line, got.GID, got.Members, tc.gid, tc.members)
		}
	}
}
