package services

import (
	"context"
	"strings"
	"time"

	"github.com/company/app/backend/internal/models"
	"github.com/company/app/backend/internal/repositories"
	"github.com/company/app/backend/internal/utils"
	"github.com/google/uuid"
)

type OrderService struct {
	orderRepo *repositories.OrderRepository
}

func NewOrderService(orderRepo *repositories.OrderRepository) *OrderService {
	return &OrderService{orderRepo: orderRepo}
}

type CreateOrderRequest struct {
	OrderDescription string   `json:"order_description" binding:"required"`
	OrderSource      string   `json:"order_source"`
	Description      string   `json:"description"`
	CustomerName     string   `json:"customer_name" binding:"required"`
	ContactNumber    string   `json:"contact_number"`
	Priority         string   `json:"priority" binding:"required,oneof=low medium high urgent"`
	AssignedTo       []string `json:"assigned_to"`
	DueDate          *string  `json:"due_date"`
	DueTime          *string  `json:"due_time"`
	OrderValue       *float64 `json:"order_value"`
}

type UpdateOrderRequest struct {
	OrderDescription string   `json:"order_description" binding:"required"`
	OrderSource      string   `json:"order_source"`
	Description      string   `json:"description"`
	CustomerName     string   `json:"customer_name" binding:"required"`
	ContactNumber    string   `json:"contact_number"`
	Priority         string   `json:"priority" binding:"required,oneof=low medium high urgent"`
	AssignedTo       []string `json:"assigned_to"`
	DueDate          *string  `json:"due_date"`
	DueTime          *string  `json:"due_time"`
	OrderValue       *float64 `json:"order_value"`
}

type UpdateOrderStatusRequest struct {
	Status string `json:"status" binding:"required,oneof=yet_to_start working waiting_for_client making done delivered cancelled"`
}

type ListOrdersParams struct {
	Search     string
	Statuses   []string
	Priorities []string
	AssignedTo []string
	Unassigned bool
	DueFrom     string
	DueTo       string
	OverdueOnly bool
	StaleOnly       bool
	IncludeArchived bool
	Page            int
	Limit      int
	SortBy     string
	SortDir    string
}

func (s *OrderService) ListOrders(ctx context.Context, p ListOrdersParams) ([]*models.OrderWithNames, int, error) {
	return s.orderRepo.List(ctx, repositories.OrderFilter{
		Search:     p.Search,
		Statuses:   p.Statuses,
		Priorities: p.Priorities,
		AssignedTo: p.AssignedTo,
		Unassigned: p.Unassigned,
		DueFrom:     p.DueFrom,
		DueTo:       p.DueTo,
		OverdueOnly: p.OverdueOnly,
		StaleOnly:       p.StaleOnly,
		IncludeArchived: p.IncludeArchived,
		Page:            p.Page,
		Limit:      p.Limit,
		SortBy:     p.SortBy,
		SortDir:    p.SortDir,
	})
}

func (s *OrderService) GetOrder(ctx context.Context, id string) (*models.OrderWithNames, error) {
	return s.orderRepo.GetByID(ctx, id)
}

func normalizeOrderSource(source string) string {
	if strings.EqualFold(strings.TrimSpace(source), "meta") {
		return "meta"
	}
	return source
}

func (s *OrderService) CreateOrder(ctx context.Context, createdBy string, req CreateOrderRequest) (*models.OrderWithNames, error) {
	req.OrderDescription = utils.Strip(req.OrderDescription)
	req.Description = utils.Strip(req.Description)
	req.CustomerName = utils.Strip(req.CustomerName)
	req.ContactNumber = utils.Strip(req.ContactNumber)

	var dueDate *time.Time
	if req.DueDate != nil && *req.DueDate != "" {
		t, err := time.Parse("2006-01-02", *req.DueDate)
		if err != nil {
			return nil, err
		}
		dueDate = &t
	}

	o := &models.Order{
		ID:               uuid.New().String(),
		OrderDescription: req.OrderDescription,
		OrderSource:      normalizeOrderSource(req.OrderSource),
		Description:      req.Description,
		CustomerName:     req.CustomerName,
		ContactNumber:    req.ContactNumber,
		Status:           "yet_to_start",
		Priority:         req.Priority,
		CreatedBy:        createdBy,
		DueDate:          dueDate,
		DueTime:          req.DueTime,
		OrderValue:       req.OrderValue,
	}
	return s.orderRepo.Create(ctx, o, req.AssignedTo)
}

func (s *OrderService) UpdateOrder(ctx context.Context, id, actorID string, req UpdateOrderRequest) error {
	req.OrderDescription = utils.Strip(req.OrderDescription)
	req.OrderSource = normalizeOrderSource(req.OrderSource)
	req.Description = utils.Strip(req.Description)
	req.CustomerName = utils.Strip(req.CustomerName)
	req.ContactNumber = utils.Strip(req.ContactNumber)
	return s.orderRepo.Update(ctx, id, actorID, req.OrderDescription, req.OrderSource, req.Description, req.CustomerName, req.ContactNumber, req.Priority, req.AssignedTo, req.DueDate, req.DueTime, req.OrderValue)
}

func (s *OrderService) UpdateStatus(ctx context.Context, id, actorID string, req UpdateOrderStatusRequest) error {
	return s.orderRepo.UpdateStatus(ctx, id, actorID, req.Status)
}

func (s *OrderService) ArchiveOrder(ctx context.Context, id, archivedBy string) error {
	return s.orderRepo.Archive(ctx, id, archivedBy)
}

func (s *OrderService) RestoreOrder(ctx context.Context, id, actorID string) error {
	return s.orderRepo.Restore(ctx, id, actorID)
}

func (s *OrderService) ListTrash(ctx context.Context, limit, offset int) ([]*repositories.TrashOrder, int, error) {
	return s.orderRepo.ListTrash(ctx, limit, offset)
}

func (s *OrderService) PermanentDeleteOrder(ctx context.Context, id, actorID string) error {
	return s.orderRepo.PermanentDelete(ctx, id, actorID)
}
