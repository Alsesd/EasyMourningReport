package registry

import (
	"slices"
	"testing"

	"legkyi/internal/core"
)

// The only codes the role editor offers outside the levels, as warned exceptions. A new permission must join an area
// or be added here on purpose.
var exceptions = []string{"transport.orders.override"}

func areaCodes(a core.AccessArea) []string {
	var out []string
	for _, l := range a.Levels {
		for _, c := range append(slices.Clone(l.Codes), l.Covers...) {
			if !slices.Contains(out, c) {
				out = append(out, c)
			}
		}
	}
	return out
}

func TestAccessAreasPartitionThePermissions(t *testing.T) {
	r := Installed()
	owner := map[string]string{} // code -> area key
	keys := map[string]bool{}
	for _, m := range r.AccessAreas() {
		for _, a := range m.Areas {
			if a.Key == "" || a.Label == "" || a.Description == "" || len(a.Levels) == 0 || keys[a.Key] {
				t.Errorf("area %q: empty text, no levels or a repeated key", a.Key)
			}
			keys[a.Key] = true
			for _, c := range areaCodes(a) {
				if pm, _, ok := r.Permission(c); !ok || pm.Name != m.Module {
					t.Errorf("%s: code %q does not belong to module %s", a.Key, c, m.Module)
				}
				if other, taken := owner[c]; taken {
					t.Errorf("code %q is in both %s and %s", c, other, a.Key)
				}
				owner[c] = a.Key
			}
		}
	}
	var outside []string
	for c := range r.Codes("") {
		if owner[c] == "" {
			outside = append(outside, c)
		}
	}
	slices.Sort(outside)
	if !slices.Equal(outside, exceptions) {
		t.Errorf("codes in no area: %v, want %v", outside, exceptions)
	}
}

// Every set of an area's codes is at most one level, so the editor never has to choose between two names.
func TestAccessLevelsAreDistinct(t *testing.T) {
	for _, m := range Installed().AccessAreas() {
		for _, a := range m.Areas {
			seen := map[string]bool{}
			for _, l := range a.Levels {
				if l.Key == "" || l.Label == "" || l.Description == "" || len(l.Codes) == 0 || seen[l.Key] {
					t.Errorf("%s/%s: empty text, no codes or a repeated key", a.Key, l.Key)
				}
				seen[l.Key] = true
				for _, c := range l.Covers {
					if slices.Contains(l.Codes, c) {
						t.Errorf("%s/%s: %q is both granted and covered", a.Key, l.Key, c)
					}
				}
			}
			codes := areaCodes(a)
			for set := 1; set < 1<<len(codes); set++ {
				var held, match []string
				for i, c := range codes {
					if set&(1<<i) != 0 {
						held = append(held, c)
					}
				}
				for _, l := range a.Levels {
					ok := !slices.ContainsFunc(l.Codes, func(c string) bool { return !slices.Contains(held, c) }) &&
						!slices.ContainsFunc(held, func(c string) bool {
							return !slices.Contains(l.Codes, c) && !slices.Contains(l.Covers, c)
						})
					if ok {
						match = append(match, l.Key)
					}
				}
				if len(match) > 1 {
					t.Errorf("%s: %v matches %v", a.Key, held, match)
				}
			}
		}
	}
}
