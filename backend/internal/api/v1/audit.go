package v1

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/company/app/backend/internal/services"
	"github.com/gin-gonic/gin"
)

type AuditHandler struct {
	auditSvc *services.AuditService
}

func NewAuditHandler(auditSvc *services.AuditService) *AuditHandler {
	return &AuditHandler{auditSvc: auditSvc}
}

func (h *AuditHandler) GetStatus(c *gin.Context) {
	ctx := c.Request.Context()
	status := h.auditSvc.Status(ctx)
	c.JSON(http.StatusOK, status)
}

func (h *AuditHandler) DownloadCSV(c *gin.Context) {
	ctx := c.Request.Context()
	rangeParam := c.DefaultQuery("range", "all") // all | today | month | custom
	fromDate := c.Query("from")                  // YYYY-MM-DD, used when range=custom
	toDate := c.Query("to")                      // YYYY-MM-DD, used when range=custom

	data, filename, err := h.auditSvc.GetCSVBytesFiltered(ctx, c.DefaultQuery("basis", "created"), rangeParam, fromDate, toDate)
	if err != nil {
		c.JSON(auditErrorStatus(err), gin.H{"error": err.Error()})
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Header("Content-Disposition", `attachment; filename="`+filename+`"`)
	c.Header("Content-Type", "text/csv")
	c.Data(http.StatusOK, "text/csv", data)
}

func (h *AuditHandler) SendEmailReport(c *gin.Context) {
	var req struct {
		Basis    string `json:"basis"`
		Range    string `json:"range"`
		FromDate string `json:"from_date"`
		ToDate   string `json:"to_date"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	if req.Range == "" {
		req.Range = "all"
	}
	if req.Basis == "" {
		req.Basis = "created"
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 12*time.Second)
	defer cancel()
	maskedTo, err := h.auditSvc.SendEmailReport(ctx, req.Basis, req.Range, req.FromDate, req.ToDate)
	if err != nil {
		c.JSON(auditErrorStatus(err), gin.H{"ok": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "message": "Report sent to " + maskedTo})
}

func auditErrorStatus(err error) int {
	if errors.Is(err, services.ErrInvalidAuditFilter) {
		return http.StatusBadRequest
	}
	return http.StatusServiceUnavailable
}

func (h *AuditHandler) TestWrite(c *gin.Context) {
	ctx := c.Request.Context()
	if err := h.auditSvc.TestWrite(ctx); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"ok": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "message": "R2 read/write verified successfully"})
}
