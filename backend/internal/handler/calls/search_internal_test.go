package calls

import (
	"testing"

	"github.com/revtex/squelch/internal/handler/shared"
)

func TestGrantFilter(t *testing.T) {
	cases := []struct {
		name   string
		grants []shared.SystemGrant
		want   any
	}{
		{"no grants allow every call", nil, nil},
		{"empty grants allow none", []shared.SystemGrant{}, ""},
		{"whole systems and talkgroups", []shared.SystemGrant{{ID: 1}, {ID: 2, Talkgroups: []int64{5, 7}}}, "1:*,2:5,2:7"},
	}
	for _, c := range cases {
		if got := grantFilter(c.grants); got != c.want {
			t.Errorf("%s: grantFilter = %#v, want %#v", c.name, got, c.want)
		}
	}
}
