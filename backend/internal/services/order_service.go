package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/company/app/backend/internal/config"
	"github.com/company/app/backend/internal/models"
	"github.com/company/app/backend/internal/repositories"
	"github.com/company/app/backend/internal/utils"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
)

type OrderService struct {
	orderRepo *repositories.OrderRepository
	cfg       *config.Config
	auditSvc  *AuditService
}

func NewOrderService(orderRepo *repositories.OrderRepository, cfg *config.Config, auditSvc *AuditService) *OrderService {
	return &OrderService{orderRepo: orderRepo, cfg: cfg, auditSvc: auditSvc}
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
	created, err := s.orderRepo.Create(ctx, o, req.AssignedTo)
	if err != nil {
		return nil, err
	}
	if s.auditSvc != nil {
		go s.auditSvc.AppendOrder(created)
	}
	return created, nil
}

func (s *OrderService) UpdateOrder(ctx context.Context, id string, req UpdateOrderRequest) error {
	req.OrderDescription = utils.Strip(req.OrderDescription)
	req.OrderSource = normalizeOrderSource(req.OrderSource)
	req.Description = utils.Strip(req.Description)
	req.CustomerName = utils.Strip(req.CustomerName)
	req.ContactNumber = utils.Strip(req.ContactNumber)
	if err := s.orderRepo.Update(ctx, id, req.OrderDescription, req.OrderSource, req.Description, req.CustomerName, req.ContactNumber, req.Priority, req.AssignedTo, req.DueDate, req.DueTime, req.OrderValue); err != nil {
		return err
	}
	if s.auditSvc != nil {
		orderID := id
		go func() {
			ctx2, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if o, err := s.orderRepo.GetByID(ctx2, orderID); err == nil {
				s.auditSvc.SyncOrder(o)
			}
		}()
	}
	return nil
}

func (s *OrderService) UpdateStatus(ctx context.Context, id string, req UpdateOrderStatusRequest) error {
	if err := s.orderRepo.UpdateStatus(ctx, id, req.Status); err != nil {
		return err
	}
	if s.auditSvc != nil {
		orderID := id
		go func() {
			ctx2, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if o, err := s.orderRepo.GetByID(ctx2, orderID); err == nil {
				s.auditSvc.SyncOrder(o)
			}
		}()
	}
	return nil
}

func (s *OrderService) ArchiveOrder(ctx context.Context, id, archivedBy string) error {
	if err := s.orderRepo.Archive(ctx, id, archivedBy); err != nil {
		return err
	}
	if s.auditSvc != nil {
		orderID := id
		go func() {
			ctx2, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if o, err := s.orderRepo.GetByID(ctx2, orderID); err == nil {
				s.auditSvc.SyncOrder(o)
			}
		}()
	}
	return nil
}

func (s *OrderService) RestoreOrder(ctx context.Context, id string) error {
	if err := s.orderRepo.Restore(ctx, id); err != nil {
		return err
	}
	if s.auditSvc != nil {
		orderID := id
		go func() {
			ctx2, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if o, err := s.orderRepo.GetByID(ctx2, orderID); err == nil {
				s.auditSvc.SyncOrder(o)
			}
		}()
	}
	return nil
}

func (s *OrderService) ListTrash(ctx context.Context, limit, offset int) ([]*repositories.TrashOrder, int, error) {
	return s.orderRepo.ListTrash(ctx, limit, offset)
}

func (s *OrderService) PermanentDeleteOrder(ctx context.Context, id string) error {
	r2Keys, err := s.DeleteArchivedOrder(ctx, id)
	if err != nil {
		return err
	}
	if len(r2Keys) > 0 && s.cfg != nil && s.cfg.R2AccountID != "" {
		if err := s.deleteR2Objects(ctx, r2Keys); err != nil {
			log.Warn().Err(err).Str("order_id", id).Msg("order attachment cleanup incomplete")
		}
	}
	return nil
}

// DeleteArchivedOrder commits the deletion and returns its attachment keys.
func (s *OrderService) DeleteArchivedOrder(ctx context.Context, id string) ([]string, error) {
	orderNumber, keys, err := s.orderRepo.PermanentDelete(ctx, id)
	if err != nil {
		return nil, err
	}
	if s.auditSvc != nil && orderNumber > 0 {
		go s.auditSvc.MarkDeleted(orderNumber)
	}
	return keys, nil
}

// ScheduleDeletedOrderFileCleanup keeps batch responses independent of storage latency.
func (s *OrderService) ScheduleDeletedOrderFileCleanup(keys []string) {
	if len(keys) == 0 || s.cfg == nil || s.cfg.R2AccountID == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := s.deleteR2Objects(ctx, keys); err != nil {
			log.Warn().Err(err).Msg("bulk order attachment cleanup incomplete")
		}
	}()
}

func (s *OrderService) deleteR2Objects(ctx context.Context, keys []string) error {
	endpoint := fmt.Sprintf("https://%s.r2.cloudflarestorage.com", s.cfg.R2AccountID)
	r2cfg, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(
			s.cfg.R2AccessKey, s.cfg.R2SecretKey, "",
		)),
		awsconfig.WithRegion("auto"),
	)
	if err != nil {
		return err
	}
	client := s3.NewFromConfig(r2cfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(endpoint)
	})
	var cleanupErr error
	for _, key := range keys {
		if key == "" {
			continue
		}
		_, err := client.DeleteObject(ctx, &s3.DeleteObjectInput{
			Bucket: aws.String(s.cfg.R2Bucket),
			Key:    aws.String(key),
		})
		cleanupErr = errors.Join(cleanupErr, err)
	}
	return cleanupErr
}
