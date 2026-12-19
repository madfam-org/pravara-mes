package repositories

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	tdb "github.com/madfam-org/pravara-mes/apps/pravara-api/internal/db"
)

// Totals on PostgreSQL, as a NOSUPERUSER NOBYPASSRLS role: which count is
// the last one, its date, and what is counted beside it. Each step adds rows
// to the same tenant and states the whole answer.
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
	check := func(step string, tenant uuid.UUID, on string, opening bool, want CountTotals) {
		t.Helper()
		if on != "" {
			want.LastCountOn, want.LastCountIsOpening = &on, &opening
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

	check("nothing registered", tenantID, "", false, CountTotals{})

	var m []uuid.UUID
	for i := 0; i < 6; i++ {
		m = append(m, material(tenantID, true))
	}
	inactive := material(tenantID, false)
	check("no count", tenantID, "", false, CountTotals{RegisteredMaterials: 6, MaterialsWithoutLine: 6})

	open := count(tenantID, false, "")
	line(tenantID, open, m[0], "2026-12-01T12:00:00Z", "")
	check("only an open count", tenantID, "", false, CountTotals{RegisteredMaterials: 6, MaterialsWithoutLine: 6})

	count(tenantID, false, "2026-12-02T12:00:00Z")
	check("a closed count with no lines", tenantID, "", false, CountTotals{RegisteredMaterials: 6, MaterialsWithoutLine: 6})

	// 02:00Z is still the 10th in Mexico City.
	first := count(tenantID, true, "2026-10-11T12:00:00Z")
	line(tenantID, first, m[0], "2026-10-11T02:00:00Z", CountLineMatched)
	check("the opening count", tenantID, "2026-10-11", true, CountTotals{
		LastCountLines: CountResultTotals{Matched: 1}, RegisteredMaterials: 6, MaterialsWithoutLine: 5})

	closedLate := count(tenantID, false, "2026-11-30T12:00:00Z")
	line(tenantID, closedLate, m[1], "2026-10-05T12:00:00Z", CountLineAdjusted)
	line(tenantID, closedLate, m[2], "2026-10-05T12:00:00Z", CountLineAdjusted)
	check("closed later but counted earlier", tenantID, "2026-10-11", true, CountTotals{
		LastCountLines: CountResultTotals{Matched: 1}, RegisteredMaterials: 6, MaterialsWithoutLine: 5})

	// Spread over two days, with every result, a line stored without one and
	// an inactive material. The other count began later but ended earlier.
	spread := count(tenantID, false, "2026-10-22T12:00:00Z")
	line(tenantID, spread, m[0], "2026-10-20T10:00:00Z", CountLineMatched)
	line(tenantID, spread, m[1], "2026-10-21T18:00:00Z", CountLineAdjusted)
	line(tenantID, spread, m[2], "2026-10-21T18:00:00Z", CountLineNeedsConversion)
	line(tenantID, spread, m[3], "2026-10-21T18:00:00Z", CountLineNotStocked)
	line(tenantID, spread, m[4], "2026-10-21T18:00:00Z", CountLineSuperseded)
	line(tenantID, spread, m[5], "2026-10-21T18:00:00Z", "")
	line(tenantID, spread, inactive, "2026-10-21T18:00:00Z", CountLineMatched)
	inside := count(tenantID, false, "2026-10-23T12:00:00Z")
	line(tenantID, inside, m[0], "2026-10-21T09:00:00Z", CountLineMatched)
	lines := CountResultTotals{Matched: 2, Adjusted: 1, NeedsConversion: 2, NotStocked: 1, Superseded: 1}
	check("a count spread over two days", tenantID, "2026-10-20", false, CountTotals{LastCountLines: lines, RegisteredMaterials: 6})

	material(tenantID, true)
	material(tenantID, false)
	check("registered after the count, and one more inactive", tenantID, "2026-10-20", false, CountTotals{
		LastCountLines: lines, RegisteredMaterials: 7, MaterialsWithoutLine: 1})

	gap(tenantID, GapOpen)
	gap(tenantID, GapOpen)
	gap(tenantID, GapResolved)
	gap(tenantID, GapSuperseded)
	want := CountTotals{LastCountLines: lines, RegisteredMaterials: 7, MaterialsWithoutLine: 1, OpenConversionGaps: 2}
	check("only open gaps", tenantID, "2026-10-20", false, want)

	// Another tenant's newer count, material and gap change nothing here.
	check("another tenant starts empty", otherID, "", false, CountTotals{})
	foreign := count(otherID, true, "2026-12-10T12:00:00Z")
	line(otherID, foreign, material(otherID, true), "2026-12-10T10:00:00Z", CountLineNotStocked)
	gap(otherID, GapOpen)
	check("another tenant is invisible", tenantID, "2026-10-20", false, want)
	check("and sees only its own", otherID, "2026-12-10", true, CountTotals{
		LastCountLines: CountResultTotals{NotStocked: 1}, RegisteredMaterials: 1, OpenConversionGaps: 1})

	// Counted last at the same moment: the one closed last.
	tie := count(tenantID, false, "2026-10-24T12:00:00Z")
	line(tenantID, tie, m[0], "2026-10-21T18:00:00Z", CountLineAdjusted)
	want.LastCountLines, want.MaterialsWithoutLine = CountResultTotals{Adjusted: 1}, 6
	check("a tie goes to the count closed last", tenantID, "2026-10-21", false, want)
}
