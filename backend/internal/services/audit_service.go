package services

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
	"github.com/company/app/backend/internal/config"
	"github.com/company/app/backend/internal/models"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/rs/zerolog/log"
)

const auditCSVKey = "audit/orders_all.csv"
const auditDateLayout = "2006-01-02"
const auditTimestampLayout = "02/01/2006 3:04 PM"

var ist = time.FixedZone("IST", 5*60*60+30*60)
var ErrInvalidAuditFilter = errors.New("invalid audit filter")

var csvHeader = []string{
	"order_id", "order_source", "order_description", "customer_name", "contact_number",
	"priority", "status", "assigned_to", "due_date", "created_by", "created_at", "archived", "deleted", "order_value",
}

type AuditService struct {
	cfg *config.Config
	db  *sqlx.DB
}

func NewAuditService(cfg *config.Config, db *sqlx.DB) *AuditService {
	return &AuditService{cfg: cfg, db: db}
}

func (s *AuditService) enabled() bool {
	return s.cfg.AuditR2Bucket != "" && s.cfg.R2AccountID != "" &&
		s.cfg.R2AccessKey != "" && s.cfg.R2SecretKey != ""
}

func (s *AuditService) emailEnabled() bool {
	return s.cfg.SMTPUser != "" && s.cfg.SMTPPass != "" && len(s.recipients()) > 0
}

type AuditStatus struct {
	StorageConfigured bool    `json:"storage_configured"`
	EmailConfigured   bool    `json:"email_configured"`
	CSVExists         bool    `json:"csv_exists"`
	CSVSizeBytes      int     `json:"csv_size_bytes"`
	CSVRowCount       int     `json:"csv_row_count"`
	CSVLastModified   *string `json:"csv_last_modified"`
	StorageError      string  `json:"storage_error,omitempty"`
	PendingExports    *int    `json:"pending_exports"`
	EmailTo           string  `json:"email_to"`
	NextDailyReport   string  `json:"next_daily_report"`
	NextMonthlyReport string  `json:"next_monthly_report"`
}

func (s *AuditService) Status(ctx context.Context) AuditStatus {
	now := time.Now().In(ist)
	today := dayStart(now)
	nextDaily := today.Add(reportDelay)
	if !now.Before(nextDaily) {
		nextDaily = nextDaily.AddDate(0, 0, 1)
	}
	thisMonth := monthStart(now)
	nextMonthly := thisMonth.Add(reportDelay)
	if !now.Before(nextMonthly) {
		nextMonthly = thisMonth.AddDate(0, 1, 0).Add(reportDelay)
	}
	st := AuditStatus{
		StorageConfigured: s.enabled(),
		EmailConfigured:   s.emailEnabled(),
		EmailTo:           maskEmail(s.recipients()),
		NextDailyReport:   nextDaily.Format(time.RFC3339),
		NextMonthlyReport: nextMonthly.Format(time.RFC3339),
	}
	var pending int
	if err := s.db.GetContext(ctx, &pending, "SELECT count(*) FROM order_audit_events WHERE exported_at IS NULL"); err == nil {
		st.PendingExports = &pending
	}
	if !st.StorageConfigured {
		return st
	}
	client, err := newR2StorageClient(ctx, s.cfg)
	if err == nil {
		var object auditObject
		object, err = s.readAuditObject(ctx, client)
		if err == nil {
			st.CSVExists = true
			st.CSVSizeBytes = len(object.data)
			st.CSVRowCount = len(object.records) - 1
			if object.modified != nil {
				updated := object.modified.Format(time.RFC3339)
				st.CSVLastModified = &updated
			}
			return st
		}
	}
	if isMissingAuditObject(err) {
		var previouslyExported bool
		if err := s.db.GetContext(ctx, &previouslyExported, "SELECT snapshot_exported FROM audit_storage_state WHERE id = 1"); err == nil && previouslyExported {
			st.StorageError = "The previously exported CSV is missing. Restore a backup to resume CSV exports."
		}
	} else {
		log.Warn().Err(err).Msg("audit: snapshot unavailable")
		st.StorageError = "The audit CSV could not be read. Check storage status and try again."
	}
	return st
}

func newR2StorageClient(ctx context.Context, cfg *config.Config) (*s3.Client, error) {
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(cfg.R2AccessKey, cfg.R2SecretKey, "")),
		awsconfig.WithRegion("auto"),
	)
	if err != nil {
		return nil, err
	}
	return s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(fmt.Sprintf("https://%s.r2.cloudflarestorage.com", cfg.R2AccountID))
		o.UsePathStyle = true
	}), nil
}

type auditObject struct {
	data     []byte
	records  [][]string
	etag     *string
	modified *time.Time
}

func isMissingAuditObject(err error) bool {
	var missing *types.NoSuchKey
	return errors.As(err, &missing)
}

func readAuditRecords(data []byte) ([][]string, error) {
	return readAuditCSV(data, csvHeader)
}

func readAuditCSV(data []byte, expectedHeader []string) ([][]string, error) {
	records, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("invalid audit CSV: %w", err)
	}
	if len(records) == 0 || !slices.Equal(records[0], expectedHeader) {
		return nil, errors.New("audit CSV header does not match the current schema")
	}
	return records, nil
}

func encodeAuditCSV(records [][]string) ([]byte, error) {
	var buf bytes.Buffer
	if err := csv.NewWriter(&buf).WriteAll(records); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (s *AuditService) readAuditObject(ctx context.Context, client *s3.Client) (auditObject, error) {
	return s.readAuditCSVObject(ctx, client, auditCSVKey, csvHeader)
}

func (s *AuditService) readAuditCSVObject(ctx context.Context, client *s3.Client, key string, header []string) (auditObject, error) {
	out, err := client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.cfg.AuditR2Bucket), Key: aws.String(key),
	})
	if err != nil {
		return auditObject{}, err
	}
	defer out.Body.Close()
	data, err := io.ReadAll(out.Body)
	if err != nil {
		return auditObject{}, err
	}
	if out.ContentLength != nil && *out.ContentLength != int64(len(data)) {
		return auditObject{}, io.ErrUnexpectedEOF
	}
	records, err := readAuditCSV(data, header)
	if err != nil {
		return auditObject{}, err
	}
	return auditObject{data: data, records: records, etag: out.ETag, modified: out.LastModified}, nil
}

func (s *AuditService) exportSnapshot(ctx context.Context, client *s3.Client, events []auditEvent, previouslyExported bool) error {
	object, err := s.readAuditObject(ctx, client)
	switch {
	case isMissingAuditObject(err):
		if previouslyExported {
			return errors.New("the previously exported audit CSV is missing; restore a backup before resuming export")
		}
		object.records = [][]string{csvHeader}
	case err != nil:
		return err
	}
	rows, err := s.applyAuditEvents(object.records, events)
	if err != nil {
		return err
	}
	data, err := encodeAuditCSV(rows)
	if err != nil {
		return err
	}
	return s.writeAuditCSVObject(ctx, client, auditCSVKey, "orders", object, data)
}

func (s *AuditService) writeAuditCSVObject(ctx context.Context, client *s3.Client, key, backupName string, previous auditObject, data []byte) error {
	if bytes.Equal(previous.data, data) {
		return nil
	}
	input := &s3.PutObjectInput{
		Bucket: aws.String(s.cfg.AuditR2Bucket), Key: aws.String(key),
		Body: bytes.NewReader(data), ContentType: aws.String("text/csv"),
	}
	if len(previous.data) == 0 {
		input.IfNoneMatch = aws.String("*")
	} else {
		// Preserve the first version seen each day before replacing the master.
		if aws.ToString(previous.etag) == "" {
			return errors.New("audit CSV storage did not return an ETag")
		}
		backupKey := "audit/backups/" + backupName + "_" + time.Now().In(ist).Format(auditDateLayout) + ".csv"
		_, err := client.PutObject(ctx, &s3.PutObjectInput{
			Bucket: input.Bucket, Key: aws.String(backupKey), IfNoneMatch: aws.String("*"),
			Body: bytes.NewReader(previous.data), ContentType: input.ContentType,
		})
		var apiErr smithy.APIError
		if err != nil && !(errors.As(err, &apiErr) && apiErr.ErrorCode() == "PreconditionFailed") {
			return fmt.Errorf("preserve audit CSV backup: %w", err)
		}
		input.IfMatch = previous.etag
	}
	_, err := client.PutObject(ctx, input)
	return err
}

type auditRange struct {
	from, to time.Time
	label    string
}

func parseAuditRange(now time.Time, name, fromDate, toDate string) (auditRange, error) {
	today := dayStart(now)
	switch name {
	case "all":
		return auditRange{label: "all_" + today.Format(auditDateLayout)}, nil
	case "today":
		return auditRange{today, today.AddDate(0, 0, 1), "today_" + today.Format(auditDateLayout)}, nil
	case "month":
		from := monthStart(now)
		return auditRange{from, from.AddDate(0, 1, 0), from.Format("2006-01")}, nil
	case "custom":
		from, fromErr := time.ParseInLocation(auditDateLayout, fromDate, ist)
		to, toErr := time.ParseInLocation(auditDateLayout, toDate, ist)
		if fromErr != nil || toErr != nil || from.Year() < 1 || to.Year() < 1 {
			return auditRange{}, fmt.Errorf("%w: use YYYY-MM-DD for both dates", ErrInvalidAuditFilter)
		}
		if to.Before(from) {
			return auditRange{}, fmt.Errorf("%w: the end date must be on or after the start date", ErrInvalidAuditFilter)
		}
		return auditRange{from, to.AddDate(0, 0, 1), fromDate + "_to_" + toDate}, nil
	default:
		return auditRange{}, fmt.Errorf("%w: unknown date range", ErrInvalidAuditFilter)
	}
}

func (s *AuditService) GetCSVBytesFiltered(ctx context.Context, basis, name, fromDate, toDate string) ([]byte, string, error) {
	period, err := parseAuditRange(time.Now(), name, fromDate, toDate)
	if err != nil {
		return nil, "", err
	}
	records, filename, err := s.auditReportRows(ctx, basis, period)
	if err != nil {
		return nil, "", err
	}
	data, err := encodeAuditDownload(records)
	return data, filename, err
}

func (s *AuditService) auditReportRows(ctx context.Context, basis string, period auditRange) ([][]string, string, error) {
	switch basis {
	case "activity":
		rows, err := s.activityRows(ctx, s.db, period)
		return rows, "order_activity_" + period.label + ".csv", err
	case "created":
		rows, err := s.orderRows(ctx, period)
		return rows, "orders_" + period.label + ".csv", err
	default:
		return nil, "", fmt.Errorf("%w: unknown report type", ErrInvalidAuditFilter)
	}
}

func encodeAuditDownload(records [][]string) ([]byte, error) {
	for _, row := range records[1:] {
		for i, value := range row {
			row[i] = spreadsheetText(value)
		}
	}
	return encodeAuditCSV(records)
}

func (s *AuditService) orderRows(ctx context.Context, period auditRange) ([][]string, error) {
	if !s.enabled() {
		return nil, errors.New("audit storage is not configured")
	}
	client, err := newR2StorageClient(ctx, s.cfg)
	if err != nil {
		return nil, errors.New("audit storage is unavailable")
	}
	object, err := s.readAuditObject(ctx, client)
	if isMissingAuditObject(err) {
		return nil, errors.New("the audit CSV has not been created yet")
	}
	if err != nil {
		log.Warn().Err(err).Msg("audit: download could not read snapshot")
		return nil, errors.New("the audit CSV could not be read")
	}
	return filterOrderRows(object.records, period)
}

func filterOrderRows(records [][]string, period auditRange) ([][]string, error) {
	if period.from.IsZero() {
		return records, nil
	}
	const createdAtColumn = 10 // readAuditRecords validates the full schema.
	filtered := [][]string{records[0]}
	for _, row := range records[1:] {
		createdAt, err := time.ParseInLocation(auditTimestampLayout, row[createdAtColumn], ist)
		if err != nil {
			return nil, errors.New("the audit CSV contains an invalid creation date")
		}
		if !createdAt.Before(period.from) && createdAt.Before(period.to) {
			filtered = append(filtered, row)
		}
	}
	return filtered, nil
}

func spreadsheetText(value string) string {
	trimmed := strings.TrimLeftFunc(value, unicode.IsSpace)
	if strings.HasPrefix(value, "\t") || strings.HasPrefix(value, "\r") || strings.HasPrefix(value, "\n") ||
		strings.HasPrefix(trimmed, "=") || strings.HasPrefix(trimmed, "+") ||
		strings.HasPrefix(trimmed, "-") || strings.HasPrefix(trimmed, "@") ||
		strings.HasPrefix(trimmed, "＝") || strings.HasPrefix(trimmed, "＋") ||
		strings.HasPrefix(trimmed, "－") || strings.HasPrefix(trimmed, "＠") {
		return "'" + value
	}
	return value
}

func (s *AuditService) TestWrite(ctx context.Context) error {
	if !s.enabled() {
		return errors.New("audit storage is not configured")
	}
	client, err := newR2StorageClient(ctx, s.cfg)
	if err != nil {
		return errors.New("audit storage is unavailable")
	}
	key := aws.String("audit/.canary-" + uuid.NewString())
	bucket := aws.String(s.cfg.AuditR2Bucket)
	payload := []byte("gift-highway-audit-canary")
	if _, err := client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: bucket, Key: key, Body: bytes.NewReader(payload),
	}); err != nil {
		log.Warn().Err(err).Msg("audit: canary write failed")
		return errors.New("audit storage write failed")
	}
	out, readErr := client.GetObject(ctx, &s3.GetObjectInput{Bucket: bucket, Key: key})
	var data []byte
	if readErr == nil {
		data, readErr = io.ReadAll(io.LimitReader(out.Body, int64(len(payload)+1)))
		out.Body.Close()
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_, deleteErr := client.DeleteObject(cleanupCtx, &s3.DeleteObjectInput{Bucket: bucket, Key: key})
	if deleteErr != nil {
		log.Warn().Err(deleteErr).Msg("audit: canary cleanup failed")
	}
	if readErr != nil || !bytes.Equal(data, payload) {
		return errors.New("audit storage read verification failed")
	}
	if deleteErr != nil {
		return errors.New("audit storage test file could not be removed")
	}
	return nil
}

func (s *AuditService) orderToRow(o *models.OrderWithNames) []string {
	dueDateTime := ""
	if o.DueDate != nil {
		dueDateTime = o.DueDate.In(ist).Format("02/01/2006")
		if o.DueTime != nil && *o.DueTime != "" {
			dueDateTime += " " + to12h(*o.DueTime)
		}
	}
	archived := "—"
	if o.IsArchived {
		if o.ArchivedAt != nil {
			archived = o.ArchivedAt.In(ist).Format(auditTimestampLayout)
		} else {
			archived = "yes"
		}
	}
	orderValueStr := ""
	if o.OrderValue != nil {
		orderValueStr = fmt.Sprintf("₹%.2f", *o.OrderValue)
	}
	return []string{
		o.Title,
		o.OrderSource,
		o.OrderDescription,
		o.CustomerName,
		o.ContactNumber,
		o.Priority,
		o.Status,
		strings.Join(o.AssignedNames, "; "),
		dueDateTime,
		o.CreatedByName,
		o.CreatedAt.In(ist).Format(auditTimestampLayout),
		archived,
		"—",
		orderValueStr,
	}
}

// to12h converts a "15:04" 24-hour time string to "3:04 PM" 12-hour format.
func to12h(t string) string {
	pt, err := time.Parse("15:04", t)
	if err != nil {
		return t
	}
	return pt.Format("3:04 PM")
}
