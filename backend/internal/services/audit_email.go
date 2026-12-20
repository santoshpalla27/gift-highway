package services

import (
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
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
		return "\nSign in as an admin to download the CSV: " + base.String() + "\n"
	}
	return "\nSign in as an admin and open Audit to download the CSV.\n"
}

func (s *AuditService) sendEmail(ctx context.Context, subject, body string) error {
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
	message := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n%s",
		sender.Address, strings.Join(recipients, ", "), mime.QEncoding.Encode("utf-8", subject),
		time.Now().Format(time.RFC1123Z), body)
	if _, err := fmt.Fprint(writer, message); err != nil {
		return err
	}
	// DATA successful means the mail server accepted the message. A QUIT
	// failure after this point must not trigger a duplicate send.
	return writer.Close()
}

func (s *AuditService) SendEmailReport(ctx context.Context, basis, name, fromDate, toDate string) (string, error) {
	period, err := parseAuditRange(time.Now(), name, fromDate, toDate)
	if err != nil {
		return "", err
	}
	if !s.emailEnabled() {
		return "", errors.New("audit email is not configured")
	}
	label := "All dates"
	if !period.from.IsZero() {
		label = period.from.Format(auditDateLayout) + " – " + period.to.AddDate(0, 0, -1).Format(auditDateLayout) + " (IST)"
	}
	var title, summary string
	switch basis {
	case "activity":
		title = "Order Activity"
		stats, err := activitySummary(ctx, s.db, period)
		if err != nil {
			log.Warn().Err(err).Msg("audit: manual activity summary unavailable")
			return "", errors.New("order activity could not be loaded")
		}
		summary = stats + "\nActivity is recorded from the introduction of the order activity log.\n"
	case "created":
		title = "Orders by Creation Date"
		records, err := s.orderRows(ctx, period)
		if err != nil {
			return "", err
		}
		summary = fmt.Sprintf("Orders in the exported snapshot: %d\n", len(records)-1)
	default:
		return "", fmt.Errorf("%w: unknown report type", ErrInvalidAuditFilter)
	}
	if err := s.sendEmail(ctx, "Gift Highway — "+title, title+"\n"+label+"\n\n"+summary+s.emailFooter()); err != nil {
		log.Warn().Err(err).Msg("audit: manual email failed")
		return "", errors.New("the audit email could not be sent")
	}
	return maskEmail(s.recipients()), nil
}

func (s *AuditService) sendScheduledReport(kind string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var schedule struct {
		Period  string    `db:"next_period"`
		Started time.Time `db:"tracking_started_at"`
	}
	err = tx.GetContext(ctx, &schedule, `
		SELECT to_char(next_period, 'YYYY-MM-DD') AS next_period, tracking_started_at FROM audit_report_schedule
		WHERE kind = $1 FOR UPDATE SKIP LOCKED
	`, kind)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	from, err := time.ParseInLocation(auditDateLayout, schedule.Period, ist)
	if err != nil {
		return err
	}
	to := from.AddDate(0, 0, 1)
	title := "Daily Order Activity " + from.Format(auditDateLayout)
	if kind == "monthly" {
		to = from.AddDate(0, 1, 0)
		title = "Monthly Order Activity " + from.Format("January 2006")
	}
	if time.Now().Before(to.Add(reportDelay)) {
		return nil
	}
	summary, err := activitySummary(ctx, tx, auditRange{from: from, to: to})
	if err != nil {
		return err
	}
	body := title + " (IST)\n\n" + summary
	if schedule.Started.After(from) {
		body += "\nTracking began on " + schedule.Started.In(ist).Format(auditTimestampLayout) + " IST. This report covers a partial period.\n"
	}
	if err := s.sendEmail(ctx, "Gift Highway — "+title, body+s.emailFooter()); err != nil {
		return err
	}
	// Advance one period per successful delivery to catch up after downtime.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO audit_report_deliveries (kind, period_start) VALUES ($1, $2::date)
	`, kind, schedule.Period); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE audit_report_schedule SET next_period = $2::date WHERE kind = $1
	`, kind, to.Format(auditDateLayout)); err != nil {
		return err
	}
	return tx.Commit()
}
