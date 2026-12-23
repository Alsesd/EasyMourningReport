package platform

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"testing"
)

type countingQuerier struct {
	Querier
	n int
}

func (c *countingQuerier) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	c.n++
	return c.Querier.QueryContext(ctx, q, args...)
}

func (c *countingQuerier) QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row {
	c.n++
	return c.Querier.QueryRowContext(ctx, q, args...)
}

// recipientsOneByOne is the definition: whoever could sign in and would then hold one of the codes.
func recipientsOneByOne(f *fx, orgID int64, codes ...string) (out []int64) {
	f.t.Helper()
	var last int64
	if err := f.tx.QueryRow("SELECT MAX(id) FROM users").Scan(&last); err != nil {
		f.t.Fatal(err)
	}
	for id := int64(1); id <= last; id++ {
		u, err := LoadUserByID(f.ctx, f.tx, id)
		if err != nil {
			f.t.Fatal(err)
		}
		if u == nil || !u.CanSignIn() || (orgID > 0 && (u.Org == nil || u.Org.ID != orgID)) {
			continue
		}
		if PrincipalFor(u, codesByScope).Can(codes...) {
			out = append(out, id)
		}
	}
	return out
}

func TestRecipientsMatchTheSignedInPermissions(t *testing.T) {
	f := newFx(t)
	closed := f.org("Closed", true)
	var all []string
	for c := range codesByScope("") {
		all = append(all, c)
	}
	slices.Sort(all)
	custom := f.role("Своя", "organisation", &f.orgA, "reports.submit", OrgUsersManage)
	stale := f.role("Застаріла", "organisation", nil, "no.such.code")
	roleSets := [][]int64{nil, {f.roleAdmin}, {f.roleStore}, {custom}, {stale}, {f.roleStore, custom}, {f.roleOrgAdmin, f.roleStore, stale}}
	for o, org := range []*int64{nil, &f.orgA, &f.orgB, &closed} {
		for r, roles := range roleSets {
			for _, active := range []bool{true, false} {
				f.user(fmt.Sprintf("u%d-%d-%v", o, r, active), org, active, roles...)
			}
		}
	}
	codeSets := [][]string{nil, {"no.such.code"}, {"reports.submit", OrgUsersManage}, all}
	for _, c := range all {
		codeSets = append(codeSets, []string{c})
	}
	some := 0
	for _, org := range []int64{0, f.orgA, f.orgB, closed} {
		for _, codes := range codeSets {
			q := &countingQuerier{Querier: f.tx}
			got, err := Recipients(f.ctx, q, codesByScope, org, codes...)
			if err != nil {
				t.Fatal(err)
			}
			if want := recipientsOneByOne(f, org, codes...); !slices.Equal(got, want) {
				t.Errorf("org %d, %v: %v, want %v", org, codes, got, want)
			}
			if q.n > 3 {
				t.Errorf("%d queries for one list of recipients", q.n)
			}
			some += len(got)
		}
	}
	if some == 0 {
		t.Fatal("the fixture never produced a recipient")
	}
}

func TestArchivedOrganisationGetsNoNotifications(t *testing.T) {
	f := newFx(t)
	uid := f.user("clerk", &f.orgA, true, f.roleStore)
	for _, archived := range []bool{false, true} {
		if _, err := f.tx.Exec("UPDATE organisations SET archived = ? WHERE id = ?", archived, f.orgA); err != nil {
			t.Fatal(err)
		}
		for _, org := range []int64{0, f.orgA} {
			got, err := Recipients(f.ctx, f.tx, codesByScope, org, "reports.submit")
			if err != nil {
				t.Fatal(err)
			}
			if slices.Contains(got, uid) == archived {
				t.Errorf("archived %v, org %d: recipients %v", archived, org, got)
			}
		}
	}
}
