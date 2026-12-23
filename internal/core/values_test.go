package core

import (
	"reflect"
	"testing"
)

func TestValidDateAndTime(t *testing.T) {
	for s, want := range map[string]bool{"2026-11-06": true, "2028-02-29": true, "2026-02-29": false, "2026-1-6": false, "": false, "2026-11-06 ": false} {
		if ValidDate(s) != want {
			t.Errorf("date %q", s)
		}
	}
	for s, want := range map[string]bool{"00:00": true, "23:59": true, "24:00": false, "9:30": false, "": false} {
		if ValidTime(s) != want {
			t.Errorf("time %q", s)
		}
	}
}

func TestInClause(t *testing.T) {
	if in, args := InClause([]int64{3, 5}); in != "(?, ?)" || !reflect.DeepEqual(args, []any{int64(3), int64(5)}) {
		t.Errorf("%s %v", in, args)
	}
	if in, args := InClause(nil); in != "(NULL)" || args != nil {
		t.Errorf("%s %v", in, args)
	}
}
