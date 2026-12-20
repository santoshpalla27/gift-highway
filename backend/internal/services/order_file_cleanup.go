package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/company/app/backend/internal/config"
	"github.com/jmoiron/sqlx"
	"github.com/rs/zerolog/log"
)

func StartOrderFileCleanup(cfg *config.Config, db *sqlx.DB) {
	if cfg.R2Bucket == "" || cfg.R2AccountID == "" || cfg.R2AccessKey == "" || cfg.R2SecretKey == "" {
		return
	}
	go runAuditWorker("order file cleanup", 10*time.Second, func() error {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		client, err := newR2StorageClient(ctx, cfg)
		if err != nil {
			return err
		}
		for i := 0; i < 20 && ctx.Err() == nil; i++ {
			worked, err := cleanNextOrderFiles(ctx, db, client, cfg.R2Bucket)
			if err != nil || !worked {
				return err
			}
		}
		return nil
	})
}

func cleanNextOrderFiles(ctx context.Context, db *sqlx.DB, client *s3.Client, bucket string) (bool, error) {
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var job struct {
		OrderID      string `db:"order_id"`
		FinalPassDue bool   `db:"final_pass_due"`
	}
	err = tx.GetContext(ctx, &job, `
		SELECT order_id, sweep_after <= clock_timestamp() AS final_pass_due
		FROM order_file_cleanup c
		WHERE next_attempt_at <= clock_timestamp()
		  AND NOT EXISTS (SELECT 1 FROM orders o WHERE o.id = c.order_id)
		ORDER BY next_attempt_at, order_id LIMIT 1 FOR UPDATE SKIP LOCKED
	`)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	cleanupCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	err = deleteOrderFiles(cleanupCtx, client, bucket, job.OrderID)
	cancel()
	switch {
	case err != nil:
		log.Warn().Err(err).Str("order_id", job.OrderID).Msg("order files will be retried")
		_, err = tx.ExecContext(ctx, `
			UPDATE order_file_cleanup SET next_attempt_at = clock_timestamp() + interval '1 minute' WHERE order_id = $1
		`, job.OrderID)
	case job.FinalPassDue:
		_, err = tx.ExecContext(ctx, "DELETE FROM order_file_cleanup WHERE order_id = $1", job.OrderID)
	default:
		_, err = tx.ExecContext(ctx, `
			UPDATE order_file_cleanup SET next_attempt_at = sweep_after WHERE order_id = $1
		`, job.OrderID)
	}
	if err != nil {
		return false, err
	}
	return true, tx.Commit()
}

func deleteOrderFiles(ctx context.Context, client *s3.Client, bucket, orderID string) error {
	for _, folder := range []string{"orders/", "portal/"} {
		prefix := folder + orderID + "/"
		for {
			page, err := client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
				Bucket: aws.String(bucket), Prefix: aws.String(prefix), MaxKeys: aws.Int32(100),
			})
			if err != nil {
				return fmt.Errorf("list %s files: %w", prefix, err)
			}
			if len(page.Contents) == 0 {
				if aws.ToBool(page.IsTruncated) {
					return fmt.Errorf("incomplete storage listing for %s", prefix)
				}
				break
			}
			for _, object := range page.Contents {
				key := aws.ToString(object.Key)
				if !strings.HasPrefix(key, prefix) {
					return fmt.Errorf("storage returned an object outside %s", prefix)
				}
				if _, err := client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(bucket), Key: object.Key}); err != nil {
					return fmt.Errorf("delete %s: %w", key, err)
				}
			}
			// Start at the beginning after deletion. The job completes only when
			// a fresh listing confirms that the prefix is empty.
		}
	}
	return nil
}
