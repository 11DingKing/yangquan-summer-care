package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/audit"
	"github.com/11DingKing/yangquan-summer-care/internal/clock"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/identity"
	"github.com/11DingKing/yangquan-summer-care/internal/repository"
)

type Service struct {
	store      repository.Transactor
	clock      clock.Clock
	sessionTTL time.Duration
	requestTTL time.Duration
}

func New(store repository.Transactor, systemClock clock.Clock, sessionTTL time.Duration) (*Service, error) {
	if store == nil || systemClock == nil || sessionTTL <= 0 {
		return nil, common.ErrInvalid
	}
	return &Service{store: store, clock: systemClock, sessionTTL: sessionTTL, requestTTL: 24 * time.Hour}, nil
}

type Actor struct {
	UserID    string
	TenantID  string
	Role      identity.Role
	RequestID string
}

func (a Actor) Validate() error {
	if !common.ValidID(a.UserID) || !common.ValidID(a.TenantID) || !a.Role.Valid() || a.RequestID == "" {
		return common.ErrUnauthorized
	}
	return nil
}

func (a Actor) Require(roles ...identity.Role) error {
	if err := a.Validate(); err != nil {
		return err
	}
	for _, role := range roles {
		if a.Role == role {
			return nil
		}
	}
	return common.ErrForbidden
}

type AuditInput struct {
	Action     string
	ObjectType string
	ObjectID   string
	Result     audit.Result
	Details    any
}

func (s *Service) appendAudit(ctx context.Context, tx repository.Tx, actor Actor, input AuditInput) error {
	id, err := common.NewID("audit")
	if err != nil {
		return fmt.Errorf("create audit id: %w", err)
	}
	event, err := audit.NewEvent(id, actor.TenantID, actor.UserID, input.Action, input.ObjectType,
		input.ObjectID, actor.RequestID, input.Result, input.Details, s.clock.Now())
	if err != nil {
		return fmt.Errorf("create audit event: %w", err)
	}
	if err := tx.Audits().Append(ctx, event); err != nil {
		return fmt.Errorf("append audit event: %w", err)
	}
	return nil
}

func randomToken() (string, error) {
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}

func transactionResult[T any](ctx context.Context, store repository.Transactor, fn func(repository.Tx) (T, error)) (T, error) {
	var result T
	err := store.WithinTransaction(ctx, func(tx repository.Tx) error {
		value, err := fn(tx)
		if err != nil {
			return err
		}
		result = value
		return nil
	})
	return result, err
}

func ensureContext(ctx context.Context) error {
	if ctx == nil {
		return common.ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return nil
}

func classifyError(err error) string {
	switch {
	case errors.Is(err, common.ErrNotFound):
		return "not_found"
	case errors.Is(err, common.ErrConflict), errors.Is(err, common.ErrVersion), errors.Is(err, common.ErrCapacity):
		return "conflict"
	case errors.Is(err, common.ErrForbidden):
		return "forbidden"
	case errors.Is(err, common.ErrUnauthorized):
		return "unauthorized"
	case errors.Is(err, common.ErrInvalid), errors.Is(err, common.ErrTransition):
		return "invalid"
	default:
		return "internal"
	}
}
