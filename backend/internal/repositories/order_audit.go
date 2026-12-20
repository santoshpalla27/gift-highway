package repositories

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/company/app/backend/internal/models"
	"github.com/jmoiron/sqlx"
)

func (r *OrderRepository) applyOrderChange(ctx context.Context, id, actorID, action, query string, args ...any) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	return commitOrderAudit(ctx, tx, id, actorID, action)
}

func commitOrderAudit(ctx context.Context, tx *sqlx.Tx, id, actorID, action string) error {
	order, err := loadOrderSnapshot(ctx, tx, id)
	if err != nil {
		return err
	}
	if err := recordOrderAudit(ctx, tx, order, actorID, action); err != nil {
		return err
	}
	return tx.Commit()
}

// The event and the order change commit together. IDs have no foreign keys so
// permanent deletion of an order or user cannot remove its audit history.
func recordOrderAudit(ctx context.Context, tx *sqlx.Tx, order *models.OrderWithNames, actorID, action string) error {
	snapshot, err := json.Marshal(order)
	if err != nil {
		return fmt.Errorf("encode order audit: %w", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO order_audit_events (order_id, order_number, actor_id, action, snapshot)
		VALUES ($1, $2, $3, $4, $5::jsonb)
	`, order.ID, order.OrderNumber, actorID, action, string(snapshot))
	if err != nil {
		return fmt.Errorf("record order audit: %w", err)
	}
	return nil
}

func loadOrderSnapshot(ctx context.Context, tx *sqlx.Tx, id string) (*models.OrderWithNames, error) {
	var order models.OrderWithNames
	err := tx.GetContext(ctx, &order, orderSelectBase+"WHERE o.id = $1", id)
	return &order, err
}
