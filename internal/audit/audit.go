package audit

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

type Entry struct {
	StaffID    *int64
	Action     string
	TargetType string
	TargetID   string
	Details    map[string]any
}

func Write(ctx context.Context, db Execer, e Entry) error {
	details := e.Details
	if details == nil {
		details = map[string]any{}
	}
	raw, err := json.Marshal(details)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx,
		`INSERT INTO audit_log (staff_id, action, target_type, target_id, details) VALUES ($1, $2, NULLIF($3, ''), NULLIF($4, ''), $5)`,
		e.StaffID, e.Action, e.TargetType, e.TargetID, raw)
	return err
}

func WriteUnlessRecent(ctx context.Context, db Execer, e Entry, detail string, window time.Duration) error {
	details := e.Details
	if details == nil {
		details = map[string]any{}
	}
	raw, err := json.Marshal(details)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `INSERT INTO audit_log (staff_id, action, target_type, target_id, details)
		SELECT $1, $2, NULLIF($3, ''), NULLIF($4, ''), $5::jsonb
		WHERE NOT EXISTS (
			SELECT 1 FROM audit_log
			WHERE target_type = NULLIF($3, '') AND target_id = NULLIF($4, '') AND action = $2
			  AND staff_id IS NOT DISTINCT FROM $1 AND details->$6 = $5::jsonb->$6
			  AND created_at > now() - make_interval(secs => $7))`,
		e.StaffID, e.Action, e.TargetType, e.TargetID, raw, detail, window.Seconds())
	return err
}
