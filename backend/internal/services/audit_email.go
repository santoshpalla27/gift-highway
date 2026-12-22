package services

import (
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"net/url"
	"strings"
	"time"

	"github.com/rs/zerolog/log"
)

const reportDelay = 5 * time.Minute

func dayStart(t time.Time) time.Time {
	t = t.In(ist)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, ist)
}

func monthStart(t time.Time) time.Time {
	t = t.In(ist)
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, ist)
}

func (s *AuditService) recipients() []string {
	var recipients []string
	for _, value := range strings.Split(s.cfg.AuditEmailTo, ",") {
		if strings.TrimSpace(value) == "" {
			continue
		}
		address, err := mail.ParseAddress(strings.TrimSpace(value))
		if err != nil {
			return nil
		}
		recipients = append(recipients, address.Address)
	}
	return recipients
}

func maskEmail(addresses []string) string {
	masked := make([]string, 0, len(addresses))
	for _, address := range addresses {
		local, domain, found := strings.Cut(address, "@")
		if found && local != "" {
			first := []rune(local)[0]
			masked = append(masked, string(first)+"***@"+domain)
		}
	}
	return strings.Join(masked, ", ")
}

func (s *AuditService) emailFooter() string {
	for _, origin := range s.cfg.AllowedOrigins {
		base, err := url.Parse(origin)
		if err != nil || base.Host == "" || base.User != nil || (base.Scheme != "https" && base.Scheme != "http") {
			continue
		}
		base.Path, base.RawPath, base.RawQuery, base.Fragment = "/admin/audit", "", "", ""
		return "\nSign in as an admin to view audit reports: " + base.String() + "\n"
	}
	return "\nSign in as an admin and open Audit to view reports.\n"
}

func (s *AuditService) sendEmail(ctx context.Context, subject, body, filename string, csvData []byte) error {
	const host = "smtp.gmail.com"
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()
	sender, err := mail.ParseAddress(s.cfg.SMTPUser)
	if err != nil || sender.Address != s.cfg.SMTPUser {
		return errors.New("the audit SMTP sender address is invalid")
	}
	recipients := s.recipients()
	if len(recipients) == 0 {
		return errors.New("audit email recipients are invalid")
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", host+":587")
	if err != nil {
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer client.Close()
	if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
		return err
	}
	if err := client.Auth(smtp.PlainAuth("", s.cfg.SMTPUser, s.cfg.SMTPPass, host)); err != nil {
		return err
	}
	if err := client.Mail(sender.Address); err != nil {
		return err
	}
	for _, recipient := range recipients {
		if err := client.Rcpt(recipient); err != nil {
			return err
		}
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	if err := writeAuditEmail(writer, sender.Address, recipients, subject, body, filename, csvData); err != nil {
		return err
	}
	// DATA successful means the mail server accepted the message. A QUIT
	// failure after this point must not trigger a duplicate send.
	return writer.Close()
}

func writeAuditEmail(w io.Writer, sender string, recipients []string, subject, body, filename string, csvData []byte) error {
	message := multipart.NewWriter(w)
	contentType := mime.FormatMediaType("multipart/mixed", map[string]string{"boundary": message.Boundary()})
	if _, err := fmt.Fprintf(w, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: %s\r\n\r\n",
		sender, strings.Join(recipients, ", "), mime.QEncoding.Encode("utf-8", subject),
		time.Now().Format(time.RFC1123Z), contentType); err != nil {
		return err
	}
	bodyPart, err := message.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {"text/plain; charset=utf-8"},
		"Content-Transfer-Encoding": {"quoted-printable"},
	})
	if err != nil {
		return err
	}
	text := quotedprintable.NewWriter(bodyPart)
	if _, err := io.WriteString(text, body); err != nil {
		return err
	}
	if err := text.Close(); err != nil {
		return err
	}

	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": filename})
	attachment, err := message.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {"text/csv; charset=utf-8"},
		"Content-Disposition":       {disposition},
		"Content-Transfer-Encoding": {"base64"},
	})
	if err != nil {
		return err
	}
	// A 57-byte input chunk produces one 76-character MIME base64 line.
	var line [78]byte
	for len(csvData) > 0 {
		chunk := min(len(csvData), 57)
		width := base64.StdEncoding.EncodedLen(chunk)
		base64.StdEncoding.Encode(line[:width], csvData[:chunk])
		line[width], line[width+1] = '\r', '\n'
		if _, err := attachment.Write(line[:width+2]); err != nil {
			return err
		}
		csvData = csvData[chunk:]
	}
	return message.Close()
}

func (s *AuditService) SendEmailReport(ctx context.Context, basis, name, fromDate, toDate string) (string, error) {
	period, err := parseAuditRange(time.Now(), name, fromDate, toDate)
	if err != nil {
		return "", err
	}
	if !s.emailEnabled() {
		return "", errors.New("audit email is not configured")
	}
	records, filename, err := s.auditReportRows(ctx, basis, period)
	if err != nil {
		return "", err
	}
	title := "Orders by Creation Date"
	summary := orderReportSummary(records)
	if basis == "activity" {
		title = "Order Activity"
		summary = activitySummary(records) + "\nActivity is recorded from the introduction of the order activity log.\n"
	}
	csvData, err := encodeAuditDownload(records)
	if err != nil {
		return "", err
	}
	if err := s.sendEmail(ctx, "Gift Highway — "+title, title+"\n"+auditPeriodLabel(period)+"\n\n"+summary+s.emailFooter(), filename, csvData); err != nil {
		log.Warn().Err(err).Msg("audit: manual email failed")
		return "", errors.New("the audit email could not be sent")
	}
	return maskEmail(s.recipients()), nil
}

func auditPeriodLabel(period auditRange) string {
	if period.from.IsZero() {
		return "All dates"
	}
	return period.from.Format(auditDateLayout) + " – " + period.to.AddDate(0, 0, -1).Format(auditDateLayout) + " (IST)"
}

func orderReportSummary(records [][]string) string {
	return fmt.Sprintf("Orders in the exported snapshot: %d\n", len(records)-1)
}

func scheduledOrderReport(kind string, from time.Time) (auditRange, string) {
	if kind == "monthly" {
		return auditRange{from, from.AddDate(0, 1, 0), from.Format("2006-01")},
			"Monthly Orders by Creation Date — " + from.Format("January 2006")
	}
	return auditRange{from, from.AddDate(0, 0, 1), from.Format(auditDateLayout)},
		"Daily Orders by Creation Date — " + from.Format(auditDateLayout)
}

func (s *AuditService) sendScheduledReport(kind string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var scheduledDate string
	err = tx.GetContext(ctx, &scheduledDate, `
		SELECT to_char(next_period, 'YYYY-MM-DD') FROM audit_report_schedule
		WHERE kind = $1 FOR UPDATE SKIP LOCKED
	`, kind)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	from, err := time.ParseInLocation(auditDateLayout, scheduledDate, ist)
	if err != nil {
		return err
	}
	period, title := scheduledOrderReport(kind, from)
	if time.Now().Before(period.to.Add(reportDelay)) {
		return nil
	}

	// Let the export worker catch up after downtime before mailing a completed
	// period from the saved order snapshot.
	var pending bool
	if err := tx.GetContext(ctx, &pending, `
		SELECT EXISTS (SELECT 1 FROM order_audit_events WHERE exported_at IS NULL AND occurred_at < $1)
	`, period.to); err != nil {
		return err
	}
	if pending {
		return nil
	}

	records, filename, err := s.auditReportRows(ctx, "created", period)
	if err != nil {
		return err
	}
	body := title + "\n" + auditPeriodLabel(period) + "\n\n" + orderReportSummary(records)
	csvData, err := encodeAuditDownload(records)
	if err != nil {
		return err
	}
	if err := s.sendEmail(ctx, "Gift Highway — "+title, body+s.emailFooter(), filename, csvData); err != nil {
		return err
	}
	// Advance one period per successful delivery to catch up after downtime.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO audit_report_deliveries (kind, period_start) VALUES ($1, $2::date)
	`, kind, scheduledDate); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE audit_report_schedule SET next_period = $2::date WHERE kind = $1
	`, kind, period.to.Format(auditDateLayout)); err != nil {
		return err
	}
	return tx.Commit()
}
