package repositories

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	tdb "github.com/madfam-org/pravara-mes/apps/pravara-api/internal/db"
)

// Totals on PostgreSQL, as a NOSUPERUSER NOBYPASSRLS role: how stale the
// active materials are, which closed count is the last one, and what is
// counted beside them. Each step changes the same tenant and states the whole
// answer.
func TestInventoryPG_CountTotals(t *testing.T) {
	admin := openPG(t)
	app := openRLSRole(t, admin)
	handle := tdb.NewTenantDB(app, nil)
	repo := NewCountRepository(handle)
	tenantID, otherID := newTenant(t, admin), newTenant(t, admin)
	ctx := context.Background()

	exec := func(query string, args ...any) {
		t.Helper()
		_, err := admin.Exec(query, args...)
		require.NoError(t, err)
	}
	at := func(s string) time.Time {
		t.Helper()
		v, err := time.Parse(time.RFC3339, s)
		require.NoError(t, err)
		return v
	}
	material := func(tenant uuid.UUID, active bool) uuid.UUID {
		t.Helper()
		id := uuid.New()
		exec(`INSERT INTO material_registry (id, tenant_id, code, name, category, base_unit, active)
			VALUES ($1, $2, $3, 'synthetic', 'other', 'pcs', $4)`, id, tenant, "M-"+id.String(), active)
		return id
	}
	// count stores a count; closedAt "" leaves it open.
	count := func(tenant uuid.UUID, opening bool, closedAt string) uuid.UUID {
		t.Helper()
		id, status := uuid.New(), CountOpen
		var closed *time.Time
		if closedAt != "" {
			v := at(closedAt)
			closed, status = &v, CountClosed
		}
		exec(`INSERT INTO inventory_counts (id, tenant_id, status, is_opening, closed_at) VALUES ($1, $2, $3, $4, $5)`,
			id, tenant, status, opening, closed)
		return id
	}
	// line stores a counted material; result "" stores NULL.
	line := func(tenant, countID, materialID uuid.UUID, countedAt, result string) {
		t.Helper()
		exec(`INSERT INTO inventory_count_lines (tenant_id, count_id, material_id, counted_quantity, unit, counted_at, result)
			VALUES ($1, $2, $3, 1, 'pcs', $4, NULLIF($5, ''))`, tenant, countID, materialID, at(countedAt), result)
	}
	gap := func(tenant uuid.UUID, status string) {
		t.Helper()
		item := uuid.New()
		exec(`INSERT INTO inventory_items (id, tenant_id, sku, name, unit) VALUES ($1, $2, $3, 'synthetic', 'pcs')`,
			item, tenant, "S-"+item.String())
		exec(`INSERT INTO inventory_conversion_gaps (tenant_id, inventory_item_id, source_type, source_id, quantity, from_unit,
			to_unit, status, resolved_at) VALUES ($1, $2, 'inventory_receipt', $3, 1, 'box', 'pcs', $4::varchar,
			CASE WHEN $4::varchar = 'open' THEN NULL ELSE NOW() END)`, tenant, item, uuid.New(), status)
	}
	// check compares the whole answer; "" is null, and a null closedOn also
	// means a null last_count_is_opening.
	check := func(step string, tenant uuid.UUID, on, closedOn string, opening bool, want CountTotals) {
		t.Helper()
		if on != "" {
			want.LastCountOn = &on
		}
		if closedOn != "" {
			want.LastClosedCountOn, want.LastCountIsOpening = &closedOn, &opening
		}
		var got *CountTotals
		require.NoError(t, tdb.RunInTenantTx(ctx, app, tenant.String(), func(ctx context.Context) error {
			// The date is UTC whatever the session's zone.
			if _, err := handle.ExecContext(ctx, `SET LOCAL TIME ZONE 'America/Mexico_City'`); err != nil {
				return err
			}
			var err error
			got, err = repo.Totals(ctx)
			return err
		}), step)
		require.Equal(t, &want, got, step)
	}

	check("nothing registered", tenantID, "", "", false, CountTotals{})

	var m []uuid.UUID
	for i := 0; i < 6; i++ {
		m = append(m, material(tenantID, true))
	}
	inactive := material(tenantID, false)
	none := CountTotals{RegisteredMaterials: 6, MaterialsNeverCounted: 6, MaterialsWithoutLine: 6}
	check("no count", tenantID, "", "", false, none)

	open := count(tenantID, false, "")
	line(tenantID, open, m[0], "2026-12-01T12:00:00Z", "")
	check("counted only in an open count is never counted", tenantID, "", "", false, none)

	count(tenantID, false, "2026-12-02T12:00:00Z")
	check("a closed count with no lines", tenantID, "", "", false, none)

	// 02:00Z is still the 10th in Mexico City.
	first := count(tenantID, true, "2026-10-11T12:00:00Z")
	line(tenantID, first, m[0], "2026-10-11T02:00:00Z", CountLineMatched)
	check("the opening count leaves five never counted", tenantID, "", "2026-10-11", true, CountTotals{
		LastCountLines: CountResultTotals{Matched: 1}, RegisteredMaterials: 6, MaterialsNeverCounted: 5, MaterialsWithoutLine: 5})

	closedLate := count(tenantID, false, "2026-11-30T12:00:00Z")
	line(tenantID, closedLate, m[1], "2026-10-05T12:00:00Z", CountLineAdjusted)
	line(tenantID, closedLate, m[2], "2026-10-05T12:00:00Z", CountLineAdjusted)
	check("closed later but counted earlier", tenantID, "", "2026-10-11", true, CountTotals{
		LastCountLines: CountResultTotals{Matched: 1}, RegisteredMaterials: 6, MaterialsNeverCounted: 3, MaterialsWithoutLine: 5})

	// Spread over two days, with every result and a line stored without one.
	spread := count(tenantID, false, "2026-10-22T12:00:00Z")
	line(tenantID, spread, m[0], "2026-10-20T10:00:00Z", CountLineMatched)
	line(tenantID, spread, m[1], "2026-10-21T18:00:00Z", CountLineAdjusted)
	line(tenantID, spread, m[2], "2026-10-21T18:00:00Z", CountLineNeedsConversion)
	line(tenantID, spread, m[3], "2026-10-21T18:00:00Z", CountLineNotStocked)
	line(tenantID, spread, m[4], "2026-10-21T18:00:00Z", CountLineSuperseded)
	line(tenantID, spread, m[5], "2026-10-21T18:00:00Z", "")
	want := CountTotals{LastCountLines: CountResultTotals{Matched: 1, Adjusted: 1, NeedsConversion: 2, NotStocked: 1, Superseded: 1},
		RegisteredMaterials: 6}
	check("every active material counted, over two days", tenantID, "2026-10-20", "2026-10-20", false, want)

	// An inactive material's line counts among the lines, not among the
	// materials: its older day is not the stalest.
	line(tenantID, closedLate, inactive, "2026-10-01T12:00:00Z", CountLineMatched)
	check("an inactive material is never the stalest", tenantID, "2026-10-20", "2026-10-20", false, want)
	line(tenantID, spread, inactive, "2026-10-21T18:00:00Z", CountLineMatched)
	want.LastCountLines.Matched = 2
	check("an inactive material's line in the last count", tenantID, "2026-10-20", "2026-10-20", false, want)

	// Began after the last count did, ended before it: not the last one, but
	// it refreshes the stalest material.
	inside := count(tenantID, false, "2026-10-23T12:00:00Z")
	line(tenantID, inside, m[0], "2026-10-21T09:00:00Z", CountLineMatched)
	check("the stalest material recounted", tenantID, "2026-10-21", "2026-10-20", false, want)

	recount := count(tenantID, false, "2026-11-15T13:00:00Z")
	line(tenantID, recount, m[1], "2026-11-15T12:00:00Z", CountLineMatched)
	want.LastCountLines, want.MaterialsWithoutLine = CountResultTotals{Matched: 1}, 5
	check("a recount of one material refreshes only last_closed_count_on", tenantID, "2026-10-21", "2026-11-15", false, want)

	added := material(tenantID, true)
	material(tenantID, false)
	uncounted := want
	uncounted.RegisteredMaterials, uncounted.MaterialsNeverCounted, uncounted.MaterialsWithoutLine = 7, 1, 6
	check("one active material never counted", tenantID, "", "2026-11-15", false, uncounted)
	exec(`UPDATE material_registry SET active = FALSE WHERE id = $1`, added)
	check("and deactivated", tenantID, "2026-10-21", "2026-11-15", false, want)

	gap(tenantID, GapOpen)
	gap(tenantID, GapOpen)
	gap(tenantID, GapResolved)
	gap(tenantID, GapSuperseded)
	want.OpenConversionGaps = 2
	check("only open gaps", tenantID, "2026-10-21", "2026-11-15", false, want)

	// Another tenant's counts, material and gap change nothing here. Its one
	// line is still the 9th in Mexico City.
	check("another tenant starts empty", otherID, "", "", false, CountTotals{})
	foreign := count(otherID, true, "2026-12-10T12:00:00Z")
	line(otherID, foreign, material(otherID, true), "2026-12-10T02:00:00Z", CountLineNotStocked)
	gap(otherID, GapOpen)
	check("another tenant is invisible", tenantID, "2026-10-21", "2026-11-15", false, want)
	check("and sees only its own", otherID, "2026-12-10", "2026-12-10", true, CountTotals{
		LastCountLines: CountResultTotals{NotStocked: 1}, RegisteredMaterials: 1, OpenConversionGaps: 1})

	// Counted last at the same moment: the one closed last.
	tie := count(tenantID, false, "2026-11-16T12:00:00Z")
	line(tenantID, tie, m[0], "2026-11-15T12:00:00Z", CountLineAdjusted)
	want.LastCountLines = CountResultTotals{Adjusted: 1}
	check("a tie goes to the count closed last", tenantID, "2026-10-21", "2026-11-15", false, want)

	exec(`UPDATE material_registry SET active = FALSE WHERE tenant_id = $1`, tenantID)
	want.RegisteredMaterials, want.MaterialsWithoutLine = 0, 0
	check("no active material", tenantID, "", "2026-11-15", false, want)
}
