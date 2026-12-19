package v1

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/rs/zerolog/log"
)

const maxOrderBatchSize = 50

type orderBatchResult struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

func (h *OrderHandler) BulkArchive(c *gin.Context) {
	uid := c.GetString("user_id")
	ids := runOrderBatch(c, func(ctx context.Context, id string) error {
		return h.archiveOrder(ctx, id, uid)
	})
	h.orderService.ScheduleOrderAuditSync(ids)
}

func (h *OrderHandler) BulkRestore(c *gin.Context) {
	uid := c.GetString("user_id")
	ids := runOrderBatch(c, func(ctx context.Context, id string) error {
		return h.restoreOrder(ctx, id, uid)
	})
	h.orderService.ScheduleOrderAuditSync(ids)
}

func (h *OrderHandler) BulkPermanentDelete(c *gin.Context) {
	var storageKeys []string
	var orderNumbers []int
	runOrderBatch(c, func(ctx context.Context, id string) error {
		orderNumber, keys, err := h.orderService.DeleteArchivedOrder(ctx, id)
		if err != nil {
			return err
		}
		storageKeys = append(storageKeys, keys...)
		orderNumbers = append(orderNumbers, orderNumber)
		h.broadcastPermanentDelete(id)
		return nil
	})
	h.orderService.ScheduleDeletedOrderFileCleanup(storageKeys)
	h.orderService.ScheduleDeletedOrderAudit(orderNumbers)
}

func runOrderBatch(c *gin.Context, apply func(context.Context, string) error) []string {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<10)
	var request struct {
		IDs []string `json:"ids"`
	}
	if err := c.ShouldBindJSON(&request); err != nil || len(request.IDs) < 1 || len(request.IDs) > maxOrderBatchSize {
		c.JSON(http.StatusBadRequest, gin.H{"error": "provide between 1 and 50 order IDs"})
		return nil
	}

	ids := make([]string, 0, len(request.IDs))
	seen := make(map[uuid.UUID]struct{}, len(request.IDs))
	for _, rawID := range request.IDs {
		id, err := uuid.Parse(rawID)
		if err != nil || id == uuid.Nil || len(rawID) != 36 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid order ID"})
			return nil
		}
		if _, duplicate := seen[id]; !duplicate {
			seen[id] = struct{}{}
			ids = append(ids, id.String())
		}
	}

	// Leave time to return a result within the HTTP server's write timeout.
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	reference := uuid.NewString()
	stream := strings.Contains(c.GetHeader("Accept"), "application/x-ndjson")
	if stream {
		c.Header("Content-Type", "application/x-ndjson")
		c.Header("Cache-Control", "no-cache, no-transform")
		c.Header("X-Accel-Buffering", "no")
		c.Status(http.StatusOK)
		c.Writer.Flush()
	}
	encoder := json.NewEncoder(c.Writer)
	results := make([]orderBatchResult, 0, len(ids))
	succeeded := make([]string, 0, len(ids))
	for _, id := range ids {
		err := ctx.Err()
		started := err == nil
		if err == nil {
			err = apply(ctx, id)
		}
		result := orderBatchResult{ID: id, Status: "succeeded"}
		switch {
		case errors.Is(err, sql.ErrNoRows):
			result.Status = "skipped"
			result.Reason = "state_changed"
		case err != nil:
			result.Status = "failed"
			result.Reason = orderBatchFailureReason(err, started)
			log.Warn().Err(err).Str("batch_reference", reference).Str("order_id", id).
				Str("reason", result.Reason).Str("route", c.FullPath()).Msg("order batch item failed")
		default:
			succeeded = append(succeeded, id)
		}
		if stream {
			if err := encoder.Encode(gin.H{"result": result, "reference": reference}); err != nil {
				break
			}
			c.Writer.Flush()
		} else {
			results = append(results, result)
		}
	}
	if !stream {
		c.JSON(http.StatusOK, gin.H{"results": results, "reference": reference})
	}
	return succeeded
}

func orderBatchFailureReason(err error, started bool) string {
	switch {
	case !started && errors.Is(err, context.DeadlineExceeded):
		return "batch_timeout"
	case errors.Is(err, context.DeadlineExceeded):
		return "order_timeout"
	case errors.Is(err, context.Canceled):
		return "request_interrupted"
	}
	var dbErr *pq.Error
	if errors.As(err, &dbErr) {
		switch dbErr.Code {
		case "55P03", "40001", "40P01":
			return "database_busy"
		case "57014":
			return "query_canceled"
		}
	}
	return "server_error"
}
