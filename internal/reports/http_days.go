package reports

import (
	"context"
	"database/sql"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"legkyi/internal/core"
)

// Daily reports over HTTP: a store fills in, saves and submits each day of a month; a reviewer reads a day,
// locks or unlocks it, and sees all stores for one day. See days.go for the storage rules.

// errDayChanged names the colleague whose save came in between (the form must be reloaded).
func errDayChanged(cur *Day) string {
	who := "інший працівник"
	if cur != nil && cur.Saved != nil && cur.Saved.ByName != "" {
		who = cur.Saved.ByName
	}
	return "Звіт за цей день щойно змінив(ла) " + who + ". Оновіть дані й перевірте кількості, щоб не задвоїти й не затерти чужі зміни."
}

func errDayClosed(day string) string {
	return "День " + formatDay(day) + " закрито опівночі. Змінити його можна, лише якщо адміністратор розблокує день."
}

const errEmptyDay = "Порожній звіт надіслати не можна: внесіть кількість хоча б одного товару. Якщо продажів справді не було, зверніться до адміністратора."

var dayRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// today is the date in the business zone (APP_TIMEZONE): the day a store reports for.
func (a *api) today() string { return a.Now().In(core.ZoneOf(a.Services)).Format("2006-01-02") }

// lastDay is the last date of a YYYY-MM period.
func lastDay(period string) string {
	t, err := time.Parse("2006-01", period)
	if err != nil {
		return period + "-31"
	}
	return t.AddDate(0, 1, -1).Format("2006-01-02")
}

// parseDate checks a YYYY-MM-DD date (a real calendar day); the message names the expected shape.
func parseDate(raw string) (string, error) {
	if !dayRE.MatchString(raw) {
		return "", core.HTTPError{Status: 400, Detail: "День має мати вигляд 2026-11-08"}
	}
	if _, err := time.Parse("2006-01-02", raw); err != nil {
		return "", core.HTTPError{Status: 400, Detail: "Такого дня немає в календарі."}
	}
	return raw, nil
}

// parseDay reads a store's day of the period from a URL: a date inside the month, not in the future.
func (a *api) parseDay(period, raw string) (string, error) {
	day, err := dayInMonth(period, raw)
	if err != nil {
		return "", err
	}
	if day > a.today() {
		return "", core.HTTPError{Status: 422, Detail: "Не можна звітувати за день, який ще не настав."}
	}
	return day, nil
}

// summaryScope reads the month and optional day of the summary: with a day, the month is the day's own.
func (a *api) summaryScope(rawPeriod, rawDay string) (string, string, error) {
	if rawDay == "" {
		p, err := a.parsePeriod(rawPeriod)
		return p, "", err
	}
	day, err := parseDate(rawDay)
	if err != nil {
		return "", "", err
	}
	if rawPeriod != "" && rawPeriod != day[:7] {
		return "", "", core.HTTPError{Status: 400, Detail: "День " + day + " не належить до місяця " + rawPeriod + "."}
	}
	return day[:7], day, nil
}

// --- DTOs -----------------------------------------------------------------------------------

// monthDayDTO is one day of a month in the day list.
type monthDayDTO struct {
	Day        string `json:"day"` // YYYY-MM-DD
	Status     string `json:"status"`
	TotalCents int64  `json:"total_cents"`
	ItemCount  int    `json:"item_count"`
	signedDTO
	// Missed: not submitted by the store before midnight (kept after a late submission).
	Missed bool `json:"missed"`
	// AutoLocked: closed automatically at midnight (the latest close), as a timestamp; absent when never.
	AutoLockedAt string `json:"auto_locked_at,omitempty"`
}

// monthDaysDTO is a month's days with their state and the range of days that can be filled.
type monthDaysDTO struct {
	ReportID   *int64        `json:"report_id"`
	StoreName  string        `json:"store_name"`
	Period     string        `json:"period"`
	Status     string        `json:"status"` // the month's: new | draft | submitted (every day submitted)
	TotalCents int64         `json:"total_cents"`
	FirstDay   string        `json:"first_day"`
	LastDay    string        `json:"last_day"` // the month's last day, or today in the current month
	Today      string        `json:"today"`
	Days       []monthDayDTO `json:"days"`
	// The months the store can open (the current one and those it has a report for), oldest first; store only.
	AvailablePeriods []string `json:"available_periods,omitempty"`
}

// dayReportDTO is one day's report form (store) or detail (reviewer).
type dayReportDTO struct {
	ReportID           *int64            `json:"report_id"`
	StoreID            int64             `json:"store_id"`
	StoreName          string            `json:"store_name"`
	StoreArchived      bool              `json:"store_archived"`
	Period             string            `json:"period"`
	Day                string            `json:"day"` // YYYY-MM-DD
	Status             string            `json:"status"`
	MonthStatus        string            `json:"month_status"`
	ReadOnly           bool              `json:"read_only"`
	CalculationEnabled bool              `json:"calculation_enabled"`
	Rows               []reportLineDTO   `json:"rows"`
	InactiveRows       []inactiveLineDTO `json:"inactive_rows"`
	InactiveTotalCents int64             `json:"inactive_total_cents"`
	TotalCents         int64             `json:"total_cents"`
	signedDTO
	Missed       bool   `json:"missed"`
	AutoLockedAt string `json:"auto_locked_at,omitempty"`
	// Revision of the day as loaded (0 = not stored yet): send it back with a save, so a save over a colleague's
	// newer change is refused (409) instead of overwriting it.
	Revision int64 `json:"revision"`
	// Saved: the employee who saved the day last (several employees may fill in one store's day).
	Saved *signatureDTO `json:"saved,omitempty"`
	// Closed: a past day without a report, closed at midnight before anything was entered (the store cannot open it).
	Closed bool `json:"closed"`
}

// dailyListItemDTO is one store's state for one day (the reviewer's register for a day).
type dailyListItemDTO struct {
	StoreID       int64  `json:"store_id"`
	StoreName     string `json:"store_name"`
	StoreArchived bool   `json:"store_archived"`
	ReportID      *int64 `json:"report_id"`
	Day           string `json:"day"`
	Status        string `json:"status"` // none | draft | submitted
	TotalCents    int64  `json:"total_cents"`
	ItemCount     int    `json:"item_count"`
	signedDTO
	Missed       bool   `json:"missed"`
	AutoLockedAt string `json:"auto_locked_at,omitempty"`
}

// missedStoreDTO is one store with the days of a month it did not submit in time.
type missedStoreDTO struct {
	StoreID   int64    `json:"store_id"`
	StoreName string   `json:"store_name"`
	ReportID  int64    `json:"report_id"`
	Days      []string `json:"days"`
	// Late: of those days, the ones submitted afterwards (after a reviewer unlocked them).
	Late []string `json:"late"`
}

func autoLockedAt(d Day) string {
	if d.AutoLocked.IsZero() {
		return ""
	}
	return core.ServedTime(d.AutoLocked)
}

// --- building blocks --------------------------------------------------------------------------

// dayState is a day as the handlers see it (status "new" and no day when nothing is stored for it).
type dayState struct {
	status string // new | draft | submitted
	items  []Item
	sigs   Signatures
	day    *Day
}

func (a *api) loadDayState(ctx context.Context, q core.Querier, rep *Report, day string) (dayState, error) {
	if rep == nil {
		return dayState{status: "new"}, nil
	}
	d, err := LoadDay(ctx, q, rep.ID, day)
	if err != nil || d == nil {
		return dayState{status: "new"}, err
	}
	items, err := LoadDayItems(ctx, q, rep.ID, day)
	if err != nil {
		return dayState{}, err
	}
	return dayState{status: d.Status, items: items, sigs: d.Signatures, day: d}, nil
}

func (a *api) dayReportDTO(ctx context.Context, q core.Querier, rep *Report, org *core.Org, period, day string) (dayReportDTO, error) {
	enabled, err := CalculationEnabled(ctx, q, org.ID)
	if err != nil {
		return dayReportDTO{}, err
	}
	st, err := a.loadDayState(ctx, q, rep, day)
	if err != nil {
		return dayReportDTO{}, err
	}
	rows, inactive, inactiveTotal, err := BuildLines(ctx, q, period, st.items, enabled)
	if err != nil {
		return dayReportDTO{}, err
	}
	d := dayReportDTO{StoreID: org.ID, StoreName: org.Name, StoreArchived: org.Archived, Period: period, Day: day,
		Status: st.status, MonthStatus: "new", CalculationEnabled: enabled, Rows: lineDTOs(rows), InactiveRows: inactiveDTOs(inactive),
		InactiveTotalCents: inactiveTotal, TotalCents: inactiveTotal, ReadOnly: st.status == "submitted"}
	for _, r := range rows {
		d.TotalCents += r.Sum
	}
	if rep != nil {
		id := rep.ID
		d.ReportID, d.MonthStatus = &id, rep.Status
		d.signedDTO = signedOf(st.status, st.sigs)
		if st.day != nil {
			d.Missed, d.AutoLockedAt, d.Revision = st.day.Missed, autoLockedAt(*st.day), st.day.Revision
			if sv := st.day.Saved; sv != nil {
				d.Saved = &signatureDTO{By: sv.ByName, At: core.ServedTime(sv.At)}
			}
		}
	}
	if st.status == "new" && day < a.today() {
		d.Closed, d.ReadOnly = true, true
	}
	return d, nil
}

func (a *api) monthDaysDTO(ctx context.Context, q core.Querier, rep *Report, org *core.Org, period string) (monthDaysDTO, error) {
	today := a.today()
	d := monthDaysDTO{StoreName: org.Name, Period: period, Status: "new", FirstDay: period + "-01", LastDay: lastDay(period),
		Today: today, Days: []monthDayDTO{}}
	if d.LastDay > today {
		d.LastDay = today
	}
	if rep == nil {
		return d, nil
	}
	id := rep.ID
	d.ReportID, d.Status = &id, rep.Status
	items, err := LoadItems(ctx, q, rep.ID)
	if err != nil {
		return d, err
	}
	d.TotalCents = ReportTotal(items)
	days, err := DayTotals(ctx, q, rep.ID)
	if err != nil {
		return d, err
	}
	for _, x := range days {
		d.Days = append(d.Days, monthDayDTO{Day: x.Day.Day, Status: x.Status, TotalCents: x.Total, ItemCount: x.Count,
			signedDTO: signedOf(x.Status, x.Signatures), Missed: x.Missed, AutoLockedAt: autoLockedAt(x.Day)})
	}
	return d, nil
}

// --- store ------------------------------------------------------------------------------------

// storeMonth checks that the store may open the month (the current one, or one it already has a report for).
func (a *api) storeMonth(ctx context.Context, q core.Querier, org int64, period string, status int) error {
	known, err := StorePeriods(ctx, q, org)
	if err != nil {
		return err
	}
	if period != a.currentPeriod() && !known[period] {
		if status == 403 {
			return core.HTTPError{Status: 403, Detail: "Звіту за " + period + " не існує."}
		}
		return core.HTTPError{Status: 404, Detail: "Звіту за " + period + " немає."}
	}
	return nil
}

func (a *api) readStoreDays(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	period, err := a.parsePeriod(core.Param(r, "period"))
	if err != nil {
		return err
	}
	ctx := r.Context()
	if err := a.storeMonth(ctx, a.Read, p.Org.ID, period, 404); err != nil {
		return err
	}
	rep, err := FindReport(ctx, a.Read, p.Org.ID, period)
	if err != nil {
		return err
	}
	d, err := a.monthDaysDTO(ctx, a.Read, rep, p.Org, period)
	if err != nil {
		return err
	}
	known, err := StorePeriods(ctx, a.Read, p.Org.ID)
	if err != nil {
		return err
	}
	known[a.currentPeriod()] = true
	for k := range known {
		d.AvailablePeriods = append(d.AvailablePeriods, k)
	}
	sort.Strings(d.AvailablePeriods)
	core.WriteJSON(w, http.StatusOK, d)
	return nil
}

func (a *api) readStoreDay(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	period, err := a.parsePeriod(core.Param(r, "period"))
	if err != nil {
		return err
	}
	day, err := a.parseDay(period, core.Param(r, "day"))
	if err != nil {
		return err
	}
	ctx := r.Context()
	if err := a.storeMonth(ctx, a.Read, p.Org.ID, period, 404); err != nil {
		return err
	}
	rep, err := FindReport(ctx, a.Read, p.Org.ID, period)
	if err != nil {
		return err
	}
	d, err := a.dayReportDTO(ctx, a.Read, rep, p.Org, period, day)
	if err != nil {
		return err
	}
	core.WriteJSON(w, http.StatusOK, d)
	return nil
}

// maxQuantity caps a day line's quantities. With a price of at most maxCents, a month of lines stays far inside
// int64 when SQL sums quantity * unit_price_cents (an overflow there turns the sum into a REAL and the reads fail).
const maxQuantity = 100_000

func readSaveLines(body *core.Body) []saveLine {
	var lines []saveLine
	for _, item := range body.ObjectList("quantities", 5000) {
		qty := item.Int("quantity", 0, false)
		if qty > maxQuantity {
			item.Fail("quantity", "Забагато", "value_error")
		}
		calc := item.OptIntMin("quantity_calc", 0)
		if calc != nil && *calc > maxQuantity {
			item.Fail("quantity_calc", "Забагато", "value_error")
		}
		lines = append(lines, saveLine{
			product: item.Int("product_id", 0, true),
			price:   item.Int("price_cents", 0, false),
			qty:     qty,
			calc:    calc,
		})
	}
	return lines
}

// formatDay renders YYYY-MM-DD as DD.MM.YYYY for notifications and the audit log.
func formatDay(day string) string {
	if t, err := time.Parse("2006-01-02", day); err == nil {
		return t.Format("02.01.2006")
	}
	return day
}

func (a *api) saveStoreDay(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	period, err := a.parsePeriod(core.Param(r, "period"))
	if err != nil {
		return err
	}
	day, err := a.parseDay(period, core.Param(r, "day"))
	if err != nil {
		return err
	}
	body, err := core.ReadBody(r)
	if err != nil {
		return err
	}
	action := body.OptLiteral("action", "draft", "draft", "submit")
	// The revision the employee's form was loaded at (optional: a client without it saves unconditionally).
	revision := body.OptInt("revision")
	lines := readSaveLines(body)
	if err := body.Err(); err != nil {
		return err
	}
	orgID, ip := p.Org.ID, a.ClientIP(r)
	var dto dayReportDTO
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		ctx := r.Context()
		if err := a.storeMonth(ctx, tx, orgID, period, 403); err != nil {
			return err
		}
		rep, err := ensureReport(ctx, tx, orgID, period)
		if err != nil {
			return err
		}
		cur, err := LoadDay(ctx, tx, rep.ID, day)
		if err != nil {
			return err
		}
		if cur != nil && cur.Status == "submitted" {
			return core.HTTPError{Status: 409, Detail: "Звіт за " + formatDay(day) + " надіслано й заблоковано. Розблокувати його може адміністратор."}
		}
		// A day closes at midnight: a past day can be changed only while a reviewer has it unlocked.
		if cur == nil && day < a.today() {
			return core.HTTPError{Status: 409, Detail: errDayClosed(day)}
		}
		// Another employee of the store changed the day after this form was loaded: refuse rather than overwrite.
		if revision != nil {
			var have int64
			if cur != nil {
				have = cur.Revision
			}
			if *revision != have {
				return core.HTTPError{Status: 409, Detail: errDayChanged(cur)}
			}
		}
		if err := EnsureDay(ctx, tx, rep.ID, day); err != nil {
			return err
		}
		items, err := LoadDayItems(ctx, tx, rep.ID, day)
		if err != nil {
			return err
		}
		editable, quantities, err := checkedQuantities(ctx, tx, period, items, lines)
		if err != nil {
			return err
		}
		if err := ReplaceDayItems(ctx, tx, rep.ID, day, editable, items, quantities); err != nil {
			return err
		}
		// An empty day cannot be submitted (every day is a working day): at least one quantity must be entered.
		if action == "submit" {
			var filled int
			if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM report_day_items WHERE report_id = ? AND day = ? AND (quantity > 0 OR quantity_calc > 0)",
				rep.ID, day).Scan(&filled); err != nil {
				return err
			}
			if filled == 0 {
				return core.HTTPError{Status: 422, Detail: errEmptyDay}
			}
		}
		if err := RebuildAggregate(ctx, tx, rep.ID, editable); err != nil {
			return err
		}
		if err := MarkDaySaved(ctx, tx, rep.ID, day, p.DisplayName(), a.Now()); err != nil {
			return err
		}
		auditAction := "збережено звіт за день"
		if action == "submit" {
			auditAction = "надіслано звіт за день"
			if err := SetDayStatus(ctx, tx, rep.ID, day, "submitted"); err != nil {
				return err
			}
			if err := SignDay(ctx, tx, rep.ID, day, KindStore, p.ID, p.DisplayName(), a.Now()); err != nil {
				return err
			}
		}
		if _, err := SyncMonthStatus(ctx, tx, rep); err != nil {
			return err
		}
		if err := a.Audit(tx, ip, p, auditAction, core.JoinNames(p.Org.Name, formatDay(day))); err != nil {
			return err
		}
		if action == "submit" {
			if err := a.NotifyHolders(ctx, tx, p.ID, 0, []string{Review}, "report.day_submitted", "Звіт за день надіслано",
				core.JoinNames(p.Org.Name, formatDay(day)), "/admin/reports/"+strconv.FormatInt(rep.ID, 10)+"?day="+day); err != nil {
				return err
			}
		}
		dto, err = a.dayReportDTO(ctx, tx, rep, p.Org, period, day)
		return err
	})
	if err != nil {
		return err
	}
	core.WriteJSON(w, http.StatusOK, dto)
	return nil
}

// --- review -----------------------------------------------------------------------------------

func (a *api) reportAndOrg(ctx context.Context, q core.Querier, r *http.Request) (*Report, *core.Org, error) {
	pm := core.Query(r)
	rid := pm.PathInt("rid")
	if err := pm.Err(); err != nil {
		return nil, nil, err
	}
	rep, err := reportOr404(ctx, q, rid)
	if err != nil {
		return nil, nil, err
	}
	org, err := a.Organisation(ctx, q, rep.StoreID)
	if err != nil {
		return nil, nil, err
	}
	if org == nil {
		org = &core.Org{ID: rep.StoreID, Name: "?"}
	}
	return rep, org, nil
}

func (a *api) readAdminDays(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	ctx := r.Context()
	rep, org, err := a.reportAndOrg(ctx, a.Read, r)
	if err != nil {
		return err
	}
	d, err := a.monthDaysDTO(ctx, a.Read, rep, org, rep.Period)
	if err != nil {
		return err
	}
	core.WriteJSON(w, http.StatusOK, d)
	return nil
}

// dayInMonth reads a date of the period (a reviewer may open any day of the report's month).
func dayInMonth(period, raw string) (string, error) {
	day, err := parseDate(raw)
	if err != nil {
		return "", err
	}
	if day[:7] != period {
		return "", core.HTTPError{Status: 400, Detail: "День " + day + " не належить до місяця " + period + "."}
	}
	return day, nil
}

func (a *api) readAdminDay(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	ctx := r.Context()
	rep, org, err := a.reportAndOrg(ctx, a.Read, r)
	if err != nil {
		return err
	}
	day, err := dayInMonth(rep.Period, core.Param(r, "day"))
	if err != nil {
		return err
	}
	d, err := a.dayReportDTO(ctx, a.Read, rep, org, rep.Period, day)
	if err != nil {
		return err
	}
	core.WriteJSON(w, http.StatusOK, d)
	return nil
}

func (a *api) updateAdminDayStatus(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	body, err := core.ReadBody(r)
	if err != nil {
		return err
	}
	target := body.Literal("status", "draft", "submitted")
	reason := strings.TrimSpace(body.OptString("reason", "", 300))
	if err := body.Err(); err != nil {
		return err
	}
	return a.reviewDay(w, r, p, target, reason)
}

func (a *api) clearMissed(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	return a.reviewDay(w, r, p, "clear-missed", "")
}

func (a *api) reviewDay(w http.ResponseWriter, r *http.Request, p *core.Caller, target, reason string) error {
	ip := a.ClientIP(r)
	var dto dayReportDTO
	err := a.Write(r.Context(), func(tx *sql.Tx) error {
		ctx := r.Context()
		rep, org, err := a.reportAndOrg(ctx, tx, r)
		if err != nil {
			return err
		}
		day, err := dayInMonth(rep.Period, core.Param(r, "day"))
		if err != nil {
			return err
		}
		cur, err := LoadDay(ctx, tx, rep.ID, day)
		if err != nil {
			return err
		}
		if cur == nil {
			return core.HTTPError{Status: 404, Detail: "Звіту за " + formatDay(day) + " немає."}
		}
		if target == "clear-missed" {
			// Independent of quantities and signatures. A reviewer clearing a flag
			// must not invalidate an in-progress store edit on a reopened day.
			if cur.Missed {
				if _, err := tx.ExecContext(ctx, "UPDATE report_days SET missed = 0 WHERE report_id = ? AND day = ?", rep.ID, day); err != nil {
					return err
				}
				if err := a.Audit(tx, ip, p, "знято позначку пропуску", core.JoinNames(org.Name, formatDay(day))); err != nil {
					return err
				}
			}
		} else if cur.Status != target {
			if err := SetDayStatus(ctx, tx, rep.ID, day, target); err != nil {
				return err
			}
			// A reviewer's lock is recorded as such and never replaces the employee's signature.
			if target == "submitted" {
				if err := SignDay(ctx, tx, rep.ID, day, KindAdmin, p.ID, p.DisplayName(), a.Now()); err != nil {
					return err
				}
			}
			if _, err := SyncMonthStatus(ctx, tx, rep); err != nil {
				return err
			}
			action := "розблоковано звіт за день"
			if target == "submitted" {
				action = "заблоковано звіт за день"
			}
			if err := a.Audit(tx, ip, p, action, core.JoinNames(org.Name, formatDay(day), reason)); err != nil {
				return err
			}
			if target == "draft" { // the store must send the day again: it closes at midnight as before
				if err := a.NotifyHolders(ctx, tx, p.ID, org.ID, []string{Submit}, "report.day_unlocked", "Звіт за "+formatDay(day)+" розблоковано",
					core.JoinNames(reason, "Перевірте й надішліть звіт до півночі."), "/report?period="+rep.Period+"&day="+day); err != nil {
					return err
				}
			}
		}
		dto, err = a.dayReportDTO(ctx, tx, rep, org, rep.Period, day)
		return err
	})
	if err != nil {
		return err
	}
	core.WriteJSON(w, http.StatusOK, dto)
	return nil
}

// listDailyReports is the register for one day: every store's state and total for that date.
func (a *api) listDailyReports(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	raw := core.Query(r).String("day")
	if raw == "" {
		raw = a.today()
	}
	day, err := parseDate(raw)
	if err != nil {
		return err
	}
	ctx := r.Context()
	reportOf := map[int64]int64{} // store -> its report of the month
	rows, err := a.Read.QueryContext(ctx, "SELECT id, store_id FROM reports WHERE period = ?", day[:7])
	if err != nil {
		return err
	}
	for rows.Next() {
		var id, sid int64
		if err := rows.Scan(&id, &sid); err != nil {
			rows.Close()
			return err
		}
		reportOf[sid] = id
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	days, err := DayOfStores(ctx, a.Read, day)
	if err != nil {
		return err
	}
	orgs, err := a.Read.QueryContext(ctx, "SELECT id, name, archived FROM organisations ORDER BY name")
	if err != nil {
		return err
	}
	defer orgs.Close()
	out := []dailyListItemDTO{}
	for orgs.Next() {
		var id int64
		var name string
		var arch int
		if err := orgs.Scan(&id, &name, &arch); err != nil {
			return err
		}
		rid, hasReport := reportOf[id]
		st, has := days[rid]
		if arch != 0 && !has {
			continue
		}
		d := dailyListItemDTO{StoreID: id, StoreName: name, StoreArchived: arch != 0, Day: day, Status: "none"}
		if hasReport {
			d.ReportID = &rid
		}
		if has {
			d.Status, d.TotalCents, d.ItemCount = st.Status, st.Total, st.Count
			d.signedDTO = signedOf(st.Status, st.Signatures)
			d.Missed, d.AutoLockedAt = st.Missed, autoLockedAt(st.Day)
		}
		out = append(out, d)
	}
	if err := orgs.Err(); err != nil {
		return err
	}
	core.WriteJSON(w, http.StatusOK, out)
	return nil
}

// listMissedDays lists, per store, the days of a month that were not submitted before midnight (the reviewer's
// record of late and missing reports).
func (a *api) listMissedDays(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	period, err := a.parsePeriod(core.Query(r).String("period"))
	if err != nil {
		return err
	}
	rows, err := a.Read.QueryContext(r.Context(), `SELECT o.id, o.name, r.id, d.day, d.submitted_at > d.auto_locked_at AND d.submitted_at > 0
		FROM report_days d JOIN reports r ON r.id = d.report_id JOIN organisations o ON o.id = r.store_id
		WHERE r.period = ? AND d.missed != 0 ORDER BY o.name, o.id, d.day`, period)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []missedStoreDTO{}
	for rows.Next() {
		var sid, rid int64
		var name, day string
		var late bool
		if err := rows.Scan(&sid, &name, &rid, &day, &late); err != nil {
			return err
		}
		if len(out) == 0 || out[len(out)-1].StoreID != sid {
			out = append(out, missedStoreDTO{StoreID: sid, StoreName: name, ReportID: rid, Days: []string{}, Late: []string{}})
		}
		cur := &out[len(out)-1]
		cur.Days = append(cur.Days, day)
		if late {
			cur.Late = append(cur.Late, day)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	core.WriteJSON(w, http.StatusOK, out)
	return nil
}
