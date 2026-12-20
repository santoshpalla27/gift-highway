package repositories

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/company/app/backend/internal/models"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

type OrderFilter struct {
	Search     string
	Statuses   []string
	Priorities []string
	AssignedTo []string // user IDs to filter by (OR logic)
	Unassigned bool     // include orders with no assignees
	DueFrom    string
	DueTo      string
	OverdueOnly bool    // due_date < today AND status NOT IN done/delivered/cancelled
	StaleOnly       bool   // updated_at < NOW()-7d AND status NOT IN done/delivered/cancelled
	IncludeArchived bool   // when true, don't filter out archived orders
	Page            int
	Limit      int
	SortBy     string // created_at | updated_at | due_date | order_number
	SortDir    string // asc | desc
}

type OrderRepository struct {
	db *sqlx.DB
}

func NewOrderRepository(db *sqlx.DB) *OrderRepository {
	return &OrderRepository{db: db}
}

const orderSelectBase = `
	SELECT
		o.id, o.order_number, o.title, o.order_description, COALESCE(o.order_source, '') AS order_source, o.description, o.customer_name, o.contact_number,
		o.status, o.priority, o.created_by, o.due_date, o.due_time,
		o.is_archived, o.archived_at, o.archived_by, o.order_value, o.created_at, o.updated_at,
		ARRAY(
			SELECT oa.user_id::text
			FROM order_assignees oa
			JOIN users u ON oa.user_id = u.id
			WHERE oa.order_id = o.id
			ORDER BY u.first_name
		) as assigned_to,
		ARRAY(
			SELECT CONCAT(u.first_name, ' ', COALESCE(u.last_name, ''))
			FROM order_assignees oa
			JOIN users u ON oa.user_id = u.id
			WHERE oa.order_id = o.id
			ORDER BY u.first_name
		) as assigned_names,
		CONCAT(cu.first_name, ' ', COALESCE(cu.last_name, '')) as created_by_name,
		CASE WHEN o.archived_by IS NOT NULL
			THEN TRIM(CONCAT(au.first_name, ' ', COALESCE(au.last_name, '')))
			ELSE NULL
		END as archived_by_name
	FROM orders o
	LEFT JOIN users cu ON o.created_by = cu.id
	LEFT JOIN users au ON o.archived_by = au.id
`

func (r *OrderRepository) buildWhere(f OrderFilter) (string, []interface{}) {
	var conditions []string
	var args []interface{}
	idx := 1

	if f.Search != "" {
		// Strip leading '#' so "#1042" matches order_number 1042
		numSearch := strings.TrimPrefix(f.Search, "#")
		conditions = append(conditions, fmt.Sprintf(
			"(o.title ILIKE $%d OR o.customer_name ILIKE $%d OR CAST(o.order_number AS TEXT) ILIKE $%d)",
			idx, idx+1, idx+2,
		))
		args = append(args, "%"+f.Search+"%", "%"+f.Search+"%", "%"+numSearch+"%")
		idx += 3
	}
	if len(f.Statuses) > 0 {
		placeholders := make([]string, len(f.Statuses))
		for i, s := range f.Statuses {
			placeholders[i] = fmt.Sprintf("$%d", idx+i)
			args = append(args, s)
		}
		conditions = append(conditions, fmt.Sprintf("o.status IN (%s)", strings.Join(placeholders, ", ")))
		idx += len(f.Statuses)
	}
	if len(f.Priorities) > 0 {
		placeholders := make([]string, len(f.Priorities))
		for i, p := range f.Priorities {
			placeholders[i] = fmt.Sprintf("$%d", idx+i)
			args = append(args, p)
		}
		conditions = append(conditions, fmt.Sprintf("o.priority IN (%s)", strings.Join(placeholders, ", ")))
		idx += len(f.Priorities)
	}
	if len(f.AssignedTo) > 0 || f.Unassigned {
		noAssignee := "NOT EXISTS (SELECT 1 FROM order_assignees oa WHERE oa.order_id = o.id)"
		if len(f.AssignedTo) > 0 && f.Unassigned {
			placeholders := make([]string, len(f.AssignedTo))
			for i := range f.AssignedTo {
				placeholders[i] = fmt.Sprintf("$%d", idx+i)
				args = append(args, f.AssignedTo[i])
			}
			conditions = append(conditions, fmt.Sprintf(
				"(%s OR EXISTS (SELECT 1 FROM order_assignees oa WHERE oa.order_id = o.id AND oa.user_id IN (%s)))",
				noAssignee, strings.Join(placeholders, ", "),
			))
			idx += len(f.AssignedTo)
		} else if f.Unassigned {
			conditions = append(conditions, noAssignee)
		} else {
			placeholders := make([]string, len(f.AssignedTo))
			for i := range f.AssignedTo {
				placeholders[i] = fmt.Sprintf("$%d", idx+i)
				args = append(args, f.AssignedTo[i])
			}
			conditions = append(conditions, fmt.Sprintf(
				"EXISTS (SELECT 1 FROM order_assignees oa WHERE oa.order_id = o.id AND oa.user_id IN (%s))",
				strings.Join(placeholders, ", "),
			))
			idx += len(f.AssignedTo)
		}
	}
	if f.DueFrom != "" {
		conditions = append(conditions, fmt.Sprintf("o.due_date >= $%d", idx))
		args = append(args, f.DueFrom)
		idx++
	}
	if f.DueTo != "" {
		conditions = append(conditions, fmt.Sprintf("o.due_date <= $%d", idx))
		args = append(args, f.DueTo)
		idx++
	}
	if f.OverdueOnly {
		conditions = append(conditions, "o.due_date < CURRENT_DATE AND o.status NOT IN ('done','delivered','cancelled')")
	}
	if f.StaleOnly {
		conditions = append(conditions, "o.updated_at < NOW() - INTERVAL '7 days' AND o.status NOT IN ('done','delivered','cancelled')")
	}
	_ = idx

	where := ""
	if len(conditions) > 0 {
		where = "WHERE " + strings.Join(conditions, " AND ")
	}
	return where, args
}

func (r *OrderRepository) List(ctx context.Context, f OrderFilter) ([]*models.OrderWithNames, int, error) {
	where, args := r.buildWhere(f)

	// Active list always excludes archived orders unless explicitly included
	archiveFilter := "AND o.is_archived = false"
	if f.IncludeArchived {
		archiveFilter = ""
	} else if where == "" {
		where = "WHERE o.is_archived = false"
		archiveFilter = ""
	}

	var total int
	if err := r.db.GetContext(ctx, &total, "SELECT COUNT(*) FROM orders o "+where+" "+archiveFilter, args...); err != nil {
		return nil, 0, err
	}

	limit := f.Limit
	if limit <= 0 {
		limit = 50
	}
	page := f.Page
	if page <= 0 {
		page = 1
	}
	offset := (page - 1) * limit

	sortCols := map[string]string{
		"created_at":   "o.created_at",
		"updated_at":   "o.updated_at",
		"due_date":     "o.due_date",
		"order_number": "o.order_number",
	}
	sortCol := "o.created_at"
	if col, ok := sortCols[f.SortBy]; ok {
		sortCol = col
	}
	sortDir := "DESC"
	if strings.EqualFold(f.SortDir, "asc") {
		sortDir = "ASC"
	}
	nullsLast := ""
	if f.SortBy == "due_date" {
		nullsLast = " NULLS LAST"
	}
	query := orderSelectBase + where + " " + archiveFilter + fmt.Sprintf(" ORDER BY %s %s%s LIMIT $%d OFFSET $%d", sortCol, sortDir, nullsLast, len(args)+1, len(args)+2)
	args = append(args, limit, offset)

	var orders []*models.OrderWithNames
	if err := r.db.SelectContext(ctx, &orders, query, args...); err != nil {
		return nil, 0, err
	}
	return orders, total, nil
}

func (r *OrderRepository) GetByID(ctx context.Context, id string) (*models.OrderWithNames, error) {
	o := &models.OrderWithNames{}
	err := r.db.GetContext(ctx, o, orderSelectBase+"WHERE o.id = $1", id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return o, err
}

func (r *OrderRepository) Create(ctx context.Context, o *models.Order, assignedTo []string) (*models.OrderWithNames, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx, `
		INSERT INTO orders (id, order_description, order_source, description, customer_name, contact_number, status, priority, created_by, due_date, due_time, order_value)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
	`, o.ID, o.OrderDescription, nullableStr(o.OrderSource), o.Description, o.CustomerName, o.ContactNumber, o.Status, o.Priority, o.CreatedBy, o.DueDate, o.DueTime, o.OrderValue)
	if err != nil {
		if pqErr, ok := err.(*pq.Error); ok && pqErr.Code == "23505" {
			return nil, ErrDuplicateTitle
		}
		return nil, err
	}

	for _, uid := range assignedTo {
		if uid == "" {
			continue
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO order_assignees (order_id, user_id) VALUES ($1, $2)`, o.ID, uid); err != nil {
			return nil, err
		}
	}

	created, err := loadOrderSnapshot(ctx, tx, o.ID)
	if err != nil {
		return nil, err
	}
	if err := recordOrderAudit(ctx, tx, created, o.CreatedBy, "created"); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return created, nil
}

func (r *OrderRepository) Update(ctx context.Context, id, actorID, orderDescription, orderSource, description, customerName, contactNumber, priority string, assignedTo []string, dueDate *string, dueTime *string, orderValue *float64) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var dd interface{}
	if dueDate != nil && *dueDate != "" {
		dd = *dueDate
	}
	var dt interface{}
	if dueTime != nil && *dueTime != "" {
		dt = *dueTime
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE orders SET order_description=$1, order_source=$2, description=$3, customer_name=$4, contact_number=$5, priority=$6, due_date=$7, due_time=$8, order_value=$9, updated_at=NOW()
		WHERE id=$10
	`, orderDescription, nullableStr(orderSource), description, customerName, contactNumber, priority, dd, dt, orderValue, id)
	if err != nil {
		return err
	}

	if _, err = tx.ExecContext(ctx, `DELETE FROM order_assignees WHERE order_id = $1`, id); err != nil {
		return err
	}

	for _, uid := range assignedTo {
		if uid == "" {
			continue
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO order_assignees (order_id, user_id) VALUES ($1, $2)`, id, uid); err != nil {
			return err
		}
	}

	return commitOrderAudit(ctx, tx, id, actorID, "updated")
}

func (r *OrderRepository) UpdateStatus(ctx context.Context, id, actorID, status string) error {
	return r.applyOrderChange(ctx, id, actorID, "status_changed", `
		UPDATE orders SET status=$1, updated_at=NOW() WHERE id=$2
	`, status, id)
}

// Archive marks an order as archived.
func (r *OrderRepository) Archive(ctx context.Context, id, archivedBy string) error {
	return r.applyOrderChange(ctx, id, archivedBy, "archived", `
		UPDATE orders SET is_archived=true, archived_at=NOW(), archived_by=$1, updated_at=NOW()
		WHERE id=$2 AND is_archived=false
	`, archivedBy, id)
}

// Restore un-archives an order.
func (r *OrderRepository) Restore(ctx context.Context, id, actorID string) error {
	return r.applyOrderChange(ctx, id, actorID, "restored", `
		UPDATE orders SET is_archived=false, archived_at=NULL, archived_by=NULL, updated_at=NOW()
		WHERE id=$1 AND is_archived=true
	`, id)
}

// TrashOrder is a lightweight struct for the trash list.
type TrashOrder struct {
	ID             string  `db:"id"              json:"id"`
	OrderNumber    int     `db:"order_number"    json:"order_number"`
	Title          string  `db:"title"           json:"title"`
	CustomerName   string  `db:"customer_name"   json:"customer_name"`
	Status         string  `db:"status"          json:"status"`
	ArchivedAt     *string `db:"archived_at"     json:"archived_at"`
	ArchivedByName *string `db:"archived_by_name" json:"archived_by_name"`
	CompletedDate  *string `db:"completed_date"  json:"completed_date"`
}

// ListTrash returns paginated archived orders and the total count.
func (r *OrderRepository) ListTrash(ctx context.Context, limit, offset int) ([]*TrashOrder, int, error) {
	var total int
	if err := r.db.GetContext(ctx, &total, `SELECT COUNT(*) FROM orders WHERE is_archived = true`); err != nil {
		return nil, 0, err
	}
	var orders []*TrashOrder
	err := r.db.SelectContext(ctx, &orders, `
		SELECT
			o.id, o.order_number, o.title, o.customer_name, o.status,
			TO_CHAR(o.archived_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"') AS archived_at,
			CASE WHEN o.archived_by IS NOT NULL
				THEN TRIM(CONCAT(au.first_name, ' ', COALESCE(au.last_name, '')))
				ELSE NULL
			END AS archived_by_name,
			NULL::text AS completed_date
		FROM orders o
		LEFT JOIN users au ON o.archived_by = au.id
		WHERE o.is_archived = true
		ORDER BY o.archived_at DESC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	return orders, total, err
}

// PermanentDelete commits the final audit snapshot and durable file cleanup
// request together with the removal of the archived order and its child rows.
func (r *OrderRepository) PermanentDelete(ctx context.Context, id, actorID string) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Lock the archived row so restore and attachment writes cannot race deletion.
	var orderNumber int
	if err := tx.GetContext(ctx, &orderNumber, `
		SELECT order_number FROM orders WHERE id=$1 AND is_archived=true FOR UPDATE
	`, id); err != nil {
		return err
	}

	order, err := loadOrderSnapshot(ctx, tx, id)
	if err != nil {
		return err
	}
	if err := recordOrderAudit(ctx, tx, order, actorID, "deleted"); err != nil {
		return err
	}
	if err := tx.GetContext(ctx, &orderNumber, `
		DELETE FROM orders WHERE id=$1 AND is_archived=true RETURNING order_number
	`, id); err != nil {
		return err
	}
	// Sweep again after outstanding presigned upload URLs have expired.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO order_file_cleanup (order_id, sweep_after)
		VALUES ($1, clock_timestamp() + interval '20 minutes')
	`, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *OrderRepository) AttachmentOrderID(ctx context.Context, id string) (string, error) {
	var orderID string
	err := r.db.GetContext(ctx, &orderID, "SELECT id FROM orders WHERE id = $1", id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return orderID, err
}

// nullableStr converts an empty string to nil for nullable DB columns.
func nullableStr(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}
