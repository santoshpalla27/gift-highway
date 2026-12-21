package v1

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/company/app/backend/internal/models"
	"github.com/company/app/backend/internal/realtime"
	"github.com/company/app/backend/internal/repositories"
	"github.com/company/app/backend/internal/services"
	"github.com/company/app/backend/internal/utils"
	"github.com/gin-gonic/gin"
)

type OrderHandler struct {
	orderService *services.OrderService
	eventService *services.EventService
	hub          *realtime.Hub
}

func NewOrderHandler(orderService *services.OrderService, eventService *services.EventService, hub *realtime.Hub) *OrderHandler {
	return &OrderHandler{orderService: orderService, eventService: eventService, hub: hub}
}

type orderResponse struct {
	ID               string   `json:"id"`
	OrderNumber      int      `json:"order_number"`
	Title            string   `json:"title"`
	OrderDescription string   `json:"order_description"`
	OrderSource      string   `json:"order_source"`
	Description      string   `json:"description"`
	CustomerName     string   `json:"customer_name"`
	ContactNumber    string   `json:"contact_number"`
	Status           string   `json:"status"`
	Priority         string   `json:"priority"`
	AssignedTo       []string `json:"assigned_to"`
	AssignedNames    []string `json:"assigned_names"`
	CreatedBy        string   `json:"created_by"`
	CreatedByName    string   `json:"created_by_name"`
	DueDate          *string  `json:"due_date"`
	DueTime          *string  `json:"due_time"`
	OrderValue       *float64 `json:"order_value"`
	IsArchived       bool     `json:"is_archived"`
	ArchivedAt       *string  `json:"archived_at"`
	ArchivedByName   *string  `json:"archived_by_name"`
	CreatedAt        string   `json:"created_at"`
	UpdatedAt        string   `json:"updated_at"`
}

func toOrderResponse(o *models.OrderWithNames) orderResponse {
	var dueDate *string
	if o.DueDate != nil {
		s := o.DueDate.Format("2006-01-02")
		dueDate = &s
	}
	var archivedAt *string
	if o.ArchivedAt != nil {
		s := o.ArchivedAt.Format(time.RFC3339)
		archivedAt = &s
	}
	assignedTo := []string(o.AssignedTo)
	if assignedTo == nil {
		assignedTo = []string{}
	}
	assignedNames := []string(o.AssignedNames)
	if assignedNames == nil {
		assignedNames = []string{}
	}
	return orderResponse{
		ID:               o.ID,
		OrderNumber:      o.OrderNumber,
		Title:            o.Title,
		OrderDescription: o.OrderDescription,
		OrderSource:      o.OrderSource,
		Description:      o.Description,
		CustomerName:     o.CustomerName,
		ContactNumber:    o.ContactNumber,
		Status:           o.Status,
		Priority:         o.Priority,
		AssignedTo:       assignedTo,
		AssignedNames:    assignedNames,
		CreatedBy:        o.CreatedBy,
		CreatedByName:    o.CreatedByName,
		DueDate:          dueDate,
		DueTime:          o.DueTime,
		OrderValue:       o.OrderValue,
		IsArchived:       o.IsArchived,
		ArchivedAt:       archivedAt,
		ArchivedByName:   o.ArchivedByName,
		CreatedAt:        o.CreatedAt.Format(time.RFC3339),
		UpdatedAt:        o.UpdatedAt.Format(time.RFC3339),
	}
}

func (h *OrderHandler) ListOrders(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))

	var assignedTo []string
	unassigned := false
	if raw := c.Query("assigned_to"); raw != "" {
		for _, id := range strings.Split(raw, ",") {
			id = strings.TrimSpace(id)
			if id == "unassigned" {
				unassigned = true
			} else if id != "" {
				assignedTo = append(assignedTo, id)
			}
		}
	}

	parseCommaList := func(raw string) []string {
		var out []string
		for _, v := range strings.Split(raw, ",") {
			if v = strings.TrimSpace(v); v != "" {
				out = append(out, v)
			}
		}
		return out
	}

	orders, total, err := h.orderService.ListOrders(c.Request.Context(), services.ListOrdersParams{
		Search:     c.Query("search"),
		Statuses:   parseCommaList(c.Query("status")),
		Priorities: parseCommaList(c.Query("priority")),
		AssignedTo: assignedTo,
		Unassigned: unassigned,
		DueFrom:     c.Query("due_from"),
		DueTo:       c.Query("due_to"),
		OverdueOnly:     c.Query("overdue") == "1",
		StaleOnly:       c.Query("stale") == "1",
		IncludeArchived: c.Query("include_archived") == "1",
		Page:       page,
		Limit:      limit,
		SortBy:     c.DefaultQuery("sort_by", "created_at"),
		SortDir:    c.DefaultQuery("sort_dir", "desc"),
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch orders"})
		return
	}

	items := make([]orderResponse, len(orders))
	for i, o := range orders {
		items[i] = toOrderResponse(o)
	}
	c.JSON(http.StatusOK, gin.H{"orders": items, "total": total, "page": page, "limit": limit})
}

func (h *OrderHandler) GetOrder(c *gin.Context) {
	id := c.Param("id")
	o, err := h.orderService.GetOrder(c.Request.Context(), id)
	if err != nil {
		if err == repositories.ErrNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch order"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"order": toOrderResponse(o)})
}

func (h *OrderHandler) CreateOrder(c *gin.Context) {
	var req services.CreateOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	userID, _ := c.Get("user_id")
	o, err := h.orderService.CreateOrder(c.Request.Context(), userID.(string), req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create order"})
		return
	}
	resp := toOrderResponse(o)
	h.hub.Broadcast(realtime.NewEvent(realtime.EventOrderCreated, o.ID, resp))

	uid := userID.(string)
	if ev, err := h.eventService.Record(c.Request.Context(), o.ID, &uid, models.EvtOrderCreated,
		map[string]string{"order_description": o.OrderDescription}); err == nil {
		h.hub.Broadcast(realtime.NewEvent(realtime.EventTimelineEvent, o.ID, toEventResponse(ev)))
	}

	c.JSON(http.StatusCreated, gin.H{"order": resp})
}

// isAssignedOrAdmin returns true when the caller is an admin or is in the order's assigned_to list.
func isAssignedOrAdmin(c *gin.Context, order *models.OrderWithNames) bool {
	role, _ := c.Get("user_role")
	if role == "admin" {
		return true
	}
	uid, _ := c.Get("user_id")
	for _, id := range order.AssignedTo {
		if id == uid.(string) {
			return true
		}
	}
	return false
}

func (h *OrderHandler) UpdateOrder(c *gin.Context) {
	id := c.Param("id")
	var req services.UpdateOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	userID, _ := c.Get("user_id")
	uid := userID.(string)
	ctx := c.Request.Context()

	// Snapshot old state for change detection + permission check
	old, err := h.orderService.GetOrder(ctx, id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}

	if !isAssignedOrAdmin(c, old) {
		c.JSON(http.StatusForbidden, gin.H{"error": "only assigned users or admins can edit this order"})
		return
	}

	// Only admin may change assignees
	role, _ := c.Get("user_role")
	if role != "admin" {
		req.AssignedTo = []string(old.AssignedTo)
	}

	if err := h.orderService.UpdateOrder(ctx, id, uid, req); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update order"})
		return
	}

	h.hub.Broadcast(realtime.NewEvent(realtime.EventOrderUpdated, id, gin.H{"id": id}))

	// Record per-field events
	if old != nil {
		if old.Priority != req.Priority {
			if ev, err := h.eventService.Record(ctx, id, &uid, models.EvtPriorityChanged,
				map[string]string{"from": old.Priority, "to": req.Priority}); err == nil {
				h.hub.Broadcast(realtime.NewEvent(realtime.EventTimelineEvent, id, toEventResponse(ev)))
			}
		}

		oldDue := ""
		if old.DueDate != nil {
			oldDue = old.DueDate.Format("2006-01-02")
		}
		newDue := ""
		if req.DueDate != nil {
			newDue = *req.DueDate
		}
		if oldDue != newDue {
			dueTime := ""
			if req.DueTime != nil {
				dueTime = *req.DueTime
			}
			if ev, err := h.eventService.Record(ctx, id, &uid, models.EvtDueDateChanged,
				map[string]string{"from": oldDue, "to": newDue, "to_time": dueTime}); err == nil {
				h.hub.Broadcast(realtime.NewEvent(realtime.EventTimelineEvent, id, toEventResponse(ev)))
			}
		}

		// Assignees: record if set changed
		oldSet := make(map[string]struct{}, len(old.AssignedTo))
		for _, v := range old.AssignedTo {
			oldSet[v] = struct{}{}
		}
		newSet := make(map[string]struct{}, len(req.AssignedTo))
		for _, v := range req.AssignedTo {
			newSet[v] = struct{}{}
		}
		var added, removed []string
		for _, id := range req.AssignedTo {
			if _, exists := oldSet[id]; !exists && id != "" {
				added = append(added, id)
			}
		}
		for _, id := range old.AssignedTo {
			if _, exists := newSet[id]; !exists {
				removed = append(removed, id)
			}
		}
		if len(added) > 0 || len(removed) > 0 {
			if ev, err := h.eventService.RecordAssignmentChange(ctx, id, uid, req.AssignedTo, added, removed); err == nil {
				h.hub.Broadcast(realtime.NewEvent(realtime.EventTimelineEvent, id, toEventResponse(ev)))
			}
		}

		var changedFields []string
		for _, field := range []struct{ name, before, after string }{
			{"order description", old.OrderDescription, req.OrderDescription},
			{"notes", old.Description, req.Description},
			{"customer name", old.CustomerName, req.CustomerName},
			{"contact number", old.ContactNumber, req.ContactNumber},
		} {
			if field.before != utils.Strip(field.after) {
				changedFields = append(changedFields, field.name)
			}
		}
		if len(changedFields) > 0 {
			if ev, err := h.eventService.Record(ctx, id, &uid, models.EvtOrderUpdated,
				map[string][]string{"changed_fields": changedFields}); err == nil {
				h.hub.Broadcast(realtime.NewEvent(realtime.EventTimelineEvent, id, toEventResponse(ev)))
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{"message": "updated"})
}

func (h *OrderHandler) UpdateStatus(c *gin.Context) {
	id := c.Param("id")
	var req services.UpdateOrderStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	userID, _ := c.Get("user_id")
	uid := userID.(string)
	ctx := c.Request.Context()

	old, err := h.orderService.GetOrder(ctx, id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}

	// Only admins may mark an order as delivered or cancelled
	if req.Status == "delivered" || req.Status == "cancelled" {
		role, _ := c.Get("user_role")
		if role != "admin" {
			c.JSON(http.StatusForbidden, gin.H{"error": "only admins can mark an order as delivered or cancelled"})
			return
		}
	}

	if err := h.orderService.UpdateStatus(ctx, id, uid, req); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update status"})
		return
	}

	h.hub.Broadcast(realtime.NewEvent(realtime.EventOrderStatus, id, gin.H{"id": id, "status": req.Status}))

	fromStatus := ""
	if old != nil {
		fromStatus = old.Status
	}
	if ev, err := h.eventService.Record(ctx, id, &uid, models.EvtStatusChanged,
		map[string]string{"from": fromStatus, "to": req.Status}); err == nil {
		h.hub.Broadcast(realtime.NewEvent(realtime.EventTimelineEvent, id, toEventResponse(ev)))
	}

	c.JSON(http.StatusOK, gin.H{"message": "status updated"})
}

func (h *OrderHandler) ArchiveOrder(c *gin.Context) {
	id := c.Param("id")
	userID, _ := c.Get("user_id")
	uid := userID.(string)

	old, err := h.orderService.GetOrder(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}
	if !isAssignedOrAdmin(c, old) {
		c.JSON(http.StatusForbidden, gin.H{"error": "only assigned users or admins can archive this order"})
		return
	}

	if err := h.archiveOrder(c.Request.Context(), id, uid); errors.Is(err, sql.ErrNoRows) {
		c.JSON(http.StatusOK, gin.H{"message": "archived"})
		return
	} else if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to archive order"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "archived"})
}

func (h *OrderHandler) archiveOrder(ctx context.Context, id, uid string) error {
	if err := h.orderService.ArchiveOrder(ctx, id, uid); err != nil {
		return err
	}
	if ev, err := h.eventService.Record(ctx, id, &uid, models.EvtOrderArchived, nil); err == nil {
		h.hub.Broadcast(realtime.NewEvent(realtime.EventTimelineEvent, id, ev))
	}
	h.hub.Broadcast(realtime.NewEvent(realtime.EventOrderUpdated, id, gin.H{"id": id, "is_archived": true}))
	return nil
}

func (h *OrderHandler) RestoreOrder(c *gin.Context) {
	id := c.Param("id")
	role, _ := c.Get("user_role")
	if role != "admin" {
		c.JSON(http.StatusForbidden, gin.H{"error": "only admins can restore orders"})
		return
	}
	userID, _ := c.Get("user_id")
	uid := userID.(string)

	if err := h.restoreOrder(c.Request.Context(), id, uid); err != nil && !errors.Is(err, sql.ErrNoRows) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to restore order"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "restored"})
}

func (h *OrderHandler) restoreOrder(ctx context.Context, id, uid string) error {
	if err := h.orderService.RestoreOrder(ctx, id, uid); err != nil {
		return err
	}
	if ev, err := h.eventService.Record(ctx, id, &uid, models.EvtOrderRestored, nil); err == nil {
		h.hub.Broadcast(realtime.NewEvent(realtime.EventTimelineEvent, id, ev))
	}
	h.hub.Broadcast(realtime.NewEvent(realtime.EventOrderUpdated, id, gin.H{"id": id, "is_archived": false}))
	return nil
}

func (h *OrderHandler) ListTrash(c *gin.Context) {
	role, _ := c.Get("user_role")
	if role != "admin" {
		c.JSON(http.StatusForbidden, gin.H{"error": "admin only"})
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	if limit < 1 || limit > 100 {
		limit = 50
	}
	offset := (page - 1) * limit

	orders, total, err := h.orderService.ListTrash(c.Request.Context(), limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch trash"})
		return
	}
	if orders == nil {
		orders = []*repositories.TrashOrder{}
	}
	c.JSON(http.StatusOK, gin.H{"orders": orders, "total": total, "page": page, "limit": limit})
}

func (h *OrderHandler) PermanentDelete(c *gin.Context) {
	id := c.Param("id")
	role, _ := c.Get("user_role")
	if role != "admin" {
		c.JSON(http.StatusForbidden, gin.H{"error": "only admins can permanently delete orders"})
		return
	}

	if err := h.orderService.PermanentDeleteOrder(c.Request.Context(), id, c.GetString("user_id")); errors.Is(err, sql.ErrNoRows) {
		c.JSON(http.StatusConflict, gin.H{"error": "order is no longer in Trash"})
		return
	} else if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete order"})
		return
	}

	h.broadcastPermanentDelete(id)
	c.JSON(http.StatusOK, gin.H{"message": "permanently deleted"})
}

func (h *OrderHandler) broadcastPermanentDelete(id string) {
	h.hub.Broadcast(realtime.NewEvent(realtime.EventOrderUpdated, id, gin.H{"id": id, "deleted": true}))
}
