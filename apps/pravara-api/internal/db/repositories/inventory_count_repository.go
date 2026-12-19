package repositories

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Count statuses and line results (inventory_counts, 035).
const (
	CountOpen   = "open"
	CountClosed = "closed"

	CountLineMatched         = "matched"
	CountLineAdjusted        = "adjusted"
	CountLineNeedsConversion = "needs_conversion"
	CountLineNotStocked      = "not_stocked"
	CountLineSuperseded      = "superseded"
)

// ErrOpeningCountExists is returned when a tenant already has its opening
// count.
var ErrOpeningCountExists = errors.New("the opening count already exists")

// Count is a physical count. Closing it posts each difference as an
// `adjustment` with reference_type 'inventory_count' (ruling I8).
type Count struct {
	ID        uuid.UUID   `json:"id"`
	Status    string      `json:"status"`
	IsOpening bool        `json:"is_opening"`
	Notes     string      `json:"notes,omitempty"`
	CreatedBy *uuid.UUID  `json:"created_by,omitempty"`
	CreatedAt time.Time   `json:"created_at"`
	ClosedBy  *uuid.UUID  `json:"closed_by,omitempty"`
	ClosedAt  *time.Time  `json:"closed_at,omitempty"`
	LineCount int         `json:"line_count"`
	Lines     []CountLine `json:"lines,omitempty"`
}

// CountLine is one material counted. The result fields are set when the
// count closes.
type CountLine struct {
	ID                   uuid.UUID  `json:"id"`
	CountID              uuid.UUID  `json:"count_id"`
	MaterialID           uuid.UUID  `json:"material_id"`
	MaterialCode         string     `json:"material_code"`
	CountedQuantity      float64    `json:"counted_quantity"`
	Unit                 string     `json:"unit"`
	CountedAt            time.Time  `json:"counted_at"`
	CountedBy            *uuid.UUID `json:"counted_by,omitempty"`
	Result               string     `json:"result,omitempty"`
	InventoryItemID      *uuid.UUID `json:"inventory_item_id,omitempty"`
	ExpectedQuantity     *float64   `json:"expected_quantity,omitempty"`
	CountedStockQuantity *float64   `json:"counted_stock_quantity,omitempty"`
	Difference           *float64   `json:"difference,omitempty"`
	TransactionID        *uuid.UUID `json:"transaction_id,omitempty"`
	// Movements recorded between counted_at and the close.
	MovementsSinceCounted *int      `json:"movements_since_counted,omitempty"`
	QuantitySinceCounted  *float64  `json:"quantity_since_counted,omitempty"`
	UpdatedAt             time.Time `json:"updated_at"`
}

// CountTotals says how stale the tenant's stock counts are and how the last
// count ended: totals and dates, never a row (no id, code, quantity or person).
type CountTotals struct {
	// UTC day of the stalest active material: each one's latest counted_at over closed counts, then the oldest of those. Null when an active material was never counted or none is active.
	LastCountOn *string `json:"last_count_on" binding:"required" format:"date" extensions:"x-nullable"`
	// UTC day the last closed count began: the earliest counted_at of its lines. Null when no closed count has a line.
	LastClosedCountOn *string `json:"last_closed_count_on" binding:"required" format:"date" extensions:"x-nullable"`
	// Whether the last closed count is the opening count. Null when there is none.
	LastCountIsOpening *bool             `json:"last_count_is_opening" binding:"required" extensions:"x-nullable"`
	LastCountLines     CountResultTotals `json:"last_count_lines" binding:"required"`
	// Active materials of the registry.
	RegisteredMaterials int `json:"registered_materials" binding:"required"`
	// Active materials with no line in any closed count.
	MaterialsNeverCounted int `json:"materials_never_counted" binding:"required"`
	// Active materials with no line in the last closed count (all of them when there is none).
	MaterialsWithoutLine int `json:"materials_without_line" binding:"required"`
	OpenConversionGaps   int `json:"open_conversion_gaps" binding:"required"`
}

// CountResultTotals is the number of lines of one closed count per result.
type CountResultTotals struct {
	Matched  int `json:"matched" binding:"required"`
	Adjusted int `json:"adjusted" binding:"required"`
	// Lines that moved no stock yet. A closed line stored without a result counts here.
	NeedsConversion int `json:"needs_conversion" binding:"required"`
	NotStocked      int `json:"not_stocked" binding:"required"`
	Superseded      int `json:"superseded" binding:"required"`
}

// CountRepository stores counts and their lines. Every statement runs in
// the tenant scope carried by ctx.
type CountRepository struct {
	db DBTX
}

// NewCountRepository creates the repository.
func NewCountRepository(db DBTX) *CountRepository { return &CountRepository{db: db} }

// Create opens a count.
func (r *CountRepository) Create(ctx context.Context, c *Count) error {
	c.ID, c.Status = uuid.New(), CountOpen
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO inventory_counts (id, tenant_id, is_opening, notes, created_by)
		VALUES ($1, NULLIF(current_setting('app.current_tenant_id', true), '')::uuid, $2, NULLIF($3, ''), $4)
		RETURNING created_at`, c.ID, c.IsOpening, c.Notes, c.CreatedBy).Scan(&c.CreatedAt)
	if uniqueViolation(err) {
		return ErrOpeningCountExists
	}
	if err != nil {
		return fmt.Errorf("create count: %w", err)
	}
	return nil
}

const countColumns = `c.id, c.status, c.is_opening, COALESCE(c.notes, ''), c.created_by, c.created_at, c.closed_by, c.closed_at,
	(SELECT count(*) FROM inventory_count_lines l WHERE l.count_id = c.id AND ` + "l." + tenantMatch + `)`

func scanCount(row interface{ Scan(...any) error }) (*Count, error) {
	var c Count
	var by, closedBy uuid.NullUUID
	var closed sql.NullTime
	if err := row.Scan(&c.ID, &c.Status, &c.IsOpening, &c.Notes, &by, &c.CreatedAt, &closedBy, &closed, &c.LineCount); err != nil {
		return nil, err
	}
	c.CreatedBy, c.ClosedBy = ptrUUID(by), ptrUUID(closedBy)
	if closed.Valid {
		c.ClosedAt = &closed.Time
	}
	return &c, nil
}

// Get returns a count without its lines (nil when not in the tenant). With
// lock, the count row is locked for update.
func (r *CountRepository) Get(ctx context.Context, id uuid.UUID, lock bool) (*Count, error) {
	q := `SELECT ` + countColumns + ` FROM inventory_counts c WHERE c.id = $1 AND ` + tenantMatchOn("c")
	if lock {
		q += ` FOR UPDATE OF c`
	}
	c, err := scanCount(r.db.QueryRowContext(ctx, q, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get count: %w", err)
	}
	return c, nil
}

// List returns the tenant's counts, newest first, with the total.
func (r *CountRepository) List(ctx context.Context, status string, limit, offset int) ([]Count, int, error) {
	where := ` WHERE ($1 = '' OR c.status = $1) AND ` + tenantMatchOn("c")
	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM inventory_counts c`+where, status).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count counts: %w", err)
	}
	rows, err := r.db.QueryContext(ctx, `SELECT `+countColumns+` FROM inventory_counts c`+where+`
		ORDER BY c.created_at DESC, c.id LIMIT $2 OFFSET $3`, status, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list counts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []Count{}
	for rows.Next() {
		c, err := scanCount(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scan count: %w", err)
		}
		out = append(out, *c)
	}
	return out, total, rows.Err()
}

const countLineColumns = `l.id, l.count_id, l.material_id, m.code, l.counted_quantity, l.unit, l.counted_at, l.counted_by,
	COALESCE(l.result, ''), l.inventory_item_id, l.expected_quantity, l.counted_stock_quantity, l.difference,
	l.transaction_id, l.movements_since_counted, l.quantity_since_counted, l.updated_at`

func scanCountLine(row interface{ Scan(...any) error }) (*CountLine, error) {
	var l CountLine
	var by, item, txn uuid.NullUUID
	var expected, stock, diff, since sql.NullFloat64
	var moves sql.NullInt64
	if err := row.Scan(&l.ID, &l.CountID, &l.MaterialID, &l.MaterialCode, &l.CountedQuantity, &l.Unit, &l.CountedAt, &by,
		&l.Result, &item, &expected, &stock, &diff, &txn, &moves, &since, &l.UpdatedAt); err != nil {
		return nil, err
	}
	if moves.Valid {
		n := int(moves.Int64)
		l.MovementsSinceCounted = &n
	}
	l.QuantitySinceCounted = ptrFloat(since)
	l.CountedBy, l.InventoryItemID, l.TransactionID = ptrUUID(by), ptrUUID(item), ptrUUID(txn)
	l.ExpectedQuantity, l.CountedStockQuantity, l.Difference = ptrFloat(expected), ptrFloat(stock), ptrFloat(diff)
	return &l, nil
}

// UpsertLine records (or re-records, while the count is open) the counted
// quantity of one material.
func (r *CountRepository) UpsertLine(ctx context.Context, l *CountLine) error {
	l.CountedQuantity = Round4(l.CountedQuantity)
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO inventory_count_lines (id, tenant_id, count_id, material_id, counted_quantity, unit, counted_at, counted_by)
		VALUES ($1, NULLIF(current_setting('app.current_tenant_id', true), '')::uuid, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (count_id, material_id) DO UPDATE SET counted_quantity = EXCLUDED.counted_quantity,
			unit = EXCLUDED.unit, counted_at = EXCLUDED.counted_at, counted_by = EXCLUDED.counted_by, updated_at = NOW()
		RETURNING id, updated_at`, uuid.New(), l.CountID, l.MaterialID, l.CountedQuantity, l.Unit, l.CountedAt, l.CountedBy,
	).Scan(&l.ID, &l.UpdatedAt)
	if err != nil {
		return fmt.Errorf("record count line: %w", err)
	}
	return nil
}

// Lines lists a count's lines by material code.
func (r *CountRepository) Lines(ctx context.Context, countID uuid.UUID) ([]CountLine, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+countLineColumns+` FROM inventory_count_lines l
		JOIN material_registry m ON m.id = l.material_id
		WHERE l.count_id = $1 AND `+tenantMatchOn("l")+` ORDER BY lower(m.code), l.id`, countID)
	if err != nil {
		return nil, fmt.Errorf("list count lines: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []CountLine{}
	for rows.Next() {
		l, err := scanCountLine(rows)
		if err != nil {
			return nil, fmt.Errorf("scan count line: %w", err)
		}
		out = append(out, *l)
	}
	return out, rows.Err()
}

// Line returns one line (nil when not in the tenant).
func (r *CountRepository) Line(ctx context.Context, id uuid.UUID) (*CountLine, error) {
	l, err := scanCountLine(r.db.QueryRowContext(ctx, `SELECT `+countLineColumns+` FROM inventory_count_lines l
		JOIN material_registry m ON m.id = l.material_id WHERE l.id = $1 AND `+tenantMatchOn("l"), id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get count line: %w", err)
	}
	return l, nil
}

// SetLineResult stores what closing (or a later conversion) did with a line.
func (r *CountRepository) SetLineResult(ctx context.Context, l *CountLine) error {
	_, err := r.db.ExecContext(ctx, `UPDATE inventory_count_lines SET result = $2, inventory_item_id = $3,
		expected_quantity = $4, counted_stock_quantity = $5, difference = $6, transaction_id = $7,
		movements_since_counted = $8, quantity_since_counted = $9, updated_at = NOW()
		WHERE id = $1 AND `+tenantMatch, l.ID, l.Result, l.InventoryItemID, l.ExpectedQuantity, l.CountedStockQuantity,
		l.Difference, l.TransactionID, l.MovementsSinceCounted, l.QuantitySinceCounted)
	if err != nil {
		return fmt.Errorf("store count line result: %w", err)
	}
	return nil
}

// Close marks the count closed.
func (r *CountRepository) Close(ctx context.Context, id uuid.UUID, by *uuid.UUID) error {
	_, err := r.db.ExecContext(ctx, `UPDATE inventory_counts SET status = 'closed', closed_at = NOW(), closed_by = $2
		WHERE id = $1 AND status = 'open' AND `+tenantMatch, id, by)
	if err != nil {
		return fmt.Errorf("close count: %w", err)
	}
	return nil
}

// NewerCount returns a closed count, other than countID, that set the
// material's stock from a line counted after at (nil when none).
func (r *CountRepository) NewerCount(ctx context.Context, materialID uuid.UUID, at time.Time, countID uuid.UUID) (*uuid.UUID, error) {
	var id uuid.UUID
	err := r.db.QueryRowContext(ctx, `
		SELECT l.count_id FROM inventory_count_lines l JOIN inventory_counts c ON c.id = l.count_id
		WHERE l.material_id = $1 AND l.counted_at > $2 AND l.count_id <> $3 AND c.status = 'closed'
		  AND l.result IN ('matched', 'adjusted') AND `+tenantMatchOn("l")+`
		ORDER BY l.counted_at DESC LIMIT 1`, materialID, at, countID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find newer count: %w", err)
	}
	return &id, nil
}

// LateCountAdjustments is the net of count adjustments posted to an item
// after at by count lines counted at or before at: corrections of stock as
// of a moment a count at at already saw, recorded later only because their
// count closed later.
func (r *CountRepository) LateCountAdjustments(ctx context.Context, itemID uuid.UUID, at time.Time) (float64, error) {
	var q float64
	err := r.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(t.quantity), 0) FROM inventory_transactions t
		JOIN inventory_count_lines l ON l.id = t.reference_id AND `+tenantMatchOn("l")+`
		WHERE t.reference_type = '`+StockReferenceCount+`' AND t.inventory_item_id = $1
		  AND t.created_at > $2 AND l.counted_at <= $2 AND `+tenantMatchOn("t"), itemID, at).Scan(&q)
	if err != nil {
		return 0, fmt.Errorf("late count adjustments: %w", err)
	}
	return Round4(q), nil
}

// Totals summarizes the tenant's counts, registry and open gaps in one
// statement (one snapshot). Only lines of closed counts are read.
//
// LastCountOn is as old as the active material counted longest ago, so a
// recount of one material never makes the whole stock look freshly counted;
// a single active material never counted empties it.
//
// The last closed count is the one counted last (greatest counted_at of its
// lines), not the one closed last; its date is its earliest counted_at, so a
// count closed late or spread over days never looks fresher than it is.
//
// Closing gives every line a result, but the column is nullable: a closed
// line without one moved no stock, so it counts as needs_conversion and the
// five results always add up to the count's lines.
func (r *CountRepository) Totals(ctx context.Context) (*CountTotals, error) {
	var t CountTotals
	var on, closedOn sql.NullString
	var opening sql.NullBool
	n := &t.LastCountLines
	err := r.db.QueryRowContext(ctx, `
		WITH closed_lines AS (
			SELECT c.id AS count_id, c.is_opening, c.closed_at, l.material_id, l.counted_at,
				COALESCE(l.result, '`+CountLineNeedsConversion+`') AS result
			FROM inventory_count_lines l
			JOIN inventory_counts c ON c.id = l.count_id AND `+tenantMatchOn("c")+`
			WHERE c.status = '`+CountClosed+`' AND `+tenantMatchOn("l")+`
		), last_count AS (
			SELECT count_id, is_opening, min(counted_at) AS began_at
			FROM closed_lines
			GROUP BY count_id, is_opening, closed_at
			ORDER BY max(counted_at) DESC, closed_at DESC, count_id DESC LIMIT 1
		), last_lines AS (
			SELECT material_id, result FROM closed_lines WHERE count_id = (SELECT count_id FROM last_count)
		), latest AS (
			SELECT material_id, max(counted_at) AS counted_at FROM closed_lines GROUP BY material_id
		)
		SELECT CASE WHEN materials.never_counted = 0
				THEN to_char(materials.stalest_at AT TIME ZONE 'UTC', 'YYYY-MM-DD') END,
			(SELECT to_char(began_at AT TIME ZONE 'UTC', 'YYYY-MM-DD') FROM last_count),
			(SELECT is_opening FROM last_count),
			lines.matched, lines.adjusted, lines.needs_conversion, lines.not_stocked, lines.superseded,
			materials.registered, materials.never_counted, materials.without_line,
			(SELECT count(*) FROM inventory_conversion_gaps g WHERE g.status = '`+GapOpen+`' AND `+tenantMatchOn("g")+`)
		FROM (
			SELECT count(*) FILTER (WHERE result = '`+CountLineMatched+`') AS matched,
				count(*) FILTER (WHERE result = '`+CountLineAdjusted+`') AS adjusted,
				count(*) FILTER (WHERE result = '`+CountLineNeedsConversion+`') AS needs_conversion,
				count(*) FILTER (WHERE result = '`+CountLineNotStocked+`') AS not_stocked,
				count(*) FILTER (WHERE result = '`+CountLineSuperseded+`') AS superseded
			FROM last_lines
		) lines, (
			SELECT count(*) AS registered, min(n.counted_at) AS stalest_at,
				count(*) FILTER (WHERE n.material_id IS NULL) AS never_counted,
				count(*) FILTER (WHERE l.material_id IS NULL) AS without_line
			FROM material_registry m
			LEFT JOIN latest n ON n.material_id = m.id
			LEFT JOIN last_lines l ON l.material_id = m.id
			WHERE m.active AND `+tenantMatchOn("m")+`
		) materials`).Scan(&on, &closedOn, &opening, &n.Matched, &n.Adjusted, &n.NeedsConversion, &n.NotStocked,
		&n.Superseded, &t.RegisteredMaterials, &t.MaterialsNeverCounted, &t.MaterialsWithoutLine, &t.OpenConversionGaps)
	if err != nil {
		return nil, fmt.Errorf("count totals: %w", err)
	}
	if on.Valid {
		t.LastCountOn = &on.String
	}
	if closedOn.Valid {
		t.LastClosedCountOn = &closedOn.String
	}
	if opening.Valid {
		t.LastCountIsOpening = &opening.Bool
	}
	return &t, nil
}
