package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/identity"
	"github.com/11DingKing/yangquan-summer-care/internal/repository"
)

type RegisterUserInput struct {
	TenantID    string        `json:"tenant_id"`
	Username    string        `json:"username"`
	DisplayName string        `json:"display_name"`
	Password    string        `json:"password"`
	Role        identity.Role `json:"role"`
}

func (s *Service) RegisterUser(ctx context.Context, actor Actor, input RegisterUserInput) (identity.User, error) {
	if err := ensureContext(ctx); err != nil {
		return identity.User{}, err
	}
	if err := actor.Require(identity.RoleCommander); err != nil {
		return identity.User{}, err
	}
	if input.TenantID != actor.TenantID {
		return identity.User{}, common.ErrForbidden
	}
	id, err := common.NewID("usr")
	if err != nil {
		return identity.User{}, err
	}
	value, err := identity.NewUser(id, input.TenantID, input.Username, input.DisplayName, input.Password, input.Role, s.clock.Now())
	if err != nil {
		return identity.User{}, err
	}
	return transactionResult(ctx, s.store, func(tx repository.Tx) (identity.User, error) {
		if err := tx.Users().Create(ctx, value); err != nil {
			return identity.User{}, common.Wrap("create", "user", value.ID, err)
		}
		if err := s.appendAudit(ctx, tx, actor, AuditInput{Action: "user.register", ObjectType: "user", ObjectID: value.ID, Result: "succeeded", Details: map[string]any{"role": value.Role}}); err != nil {
			return identity.User{}, err
		}
		return value, nil
	})
}

type LoginInput struct {
	TenantID string `json:"tenant_id"`
	Username string `json:"username"`
	Password string `json:"password"`
}

type LoginResult struct {
	Token     string        `json:"token"`
	ExpiresAt time.Time     `json:"expires_at"`
	User      identity.User `json:"user"`
}

func (s *Service) Login(ctx context.Context, input LoginInput) (LoginResult, error) {
	if err := ensureContext(ctx); err != nil {
		return LoginResult{}, err
	}
	if !common.ValidID(input.TenantID) || strings.TrimSpace(input.Username) == "" || input.Password == "" {
		return LoginResult{}, common.ErrInvalid
	}
	rawToken, err := randomToken()
	if err != nil {
		return LoginResult{}, fmt.Errorf("generate session token: %w", err)
	}
	now := s.clock.Now()
	return transactionResult(ctx, s.store, func(tx repository.Tx) (LoginResult, error) {
		user, err := tx.Users().GetByUsername(ctx, input.TenantID, strings.ToLower(strings.TrimSpace(input.Username)))
		if err != nil {
			return LoginResult{}, common.ErrUnauthorized
		}
		if !user.Active || !user.CheckPassword(input.Password) {
			return LoginResult{}, common.ErrUnauthorized
		}
		session, err := identity.NewSession(rawToken, user, now, s.sessionTTL)
		if err != nil {
			return LoginResult{}, err
		}
		if err := tx.Sessions().Create(ctx, session); err != nil {
			return LoginResult{}, common.Wrap("create", "session", user.ID, err)
		}
		return LoginResult{Token: rawToken, ExpiresAt: session.ExpiresAt, User: user}, nil
	})
}

func (s *Service) Authenticate(ctx context.Context, rawToken, requestID string) (Actor, error) {
	if err := ensureContext(ctx); err != nil {
		return Actor{}, err
	}
	if strings.TrimSpace(rawToken) == "" || strings.TrimSpace(requestID) == "" {
		return Actor{}, common.ErrUnauthorized
	}
	return transactionResult(ctx, s.store, func(tx repository.Tx) (Actor, error) {
		session, err := tx.Sessions().Get(ctx, identity.HashToken(rawToken))
		if err != nil || !session.ValidAt(s.clock.Now()) {
			return Actor{}, common.ErrUnauthorized
		}
		user, err := tx.Users().Get(ctx, session.TenantID, session.UserID)
		if err != nil || !user.Active || user.Role != session.Role {
			return Actor{}, common.ErrUnauthorized
		}
		return Actor{UserID: user.ID, TenantID: user.TenantID, Role: user.Role, RequestID: requestID}, nil
	})
}

func (s *Service) Logout(ctx context.Context, actor Actor, rawToken string) error {
	if err := ensureContext(ctx); err != nil {
		return err
	}
	if err := actor.Validate(); err != nil {
		return err
	}
	return s.store.WithinTransaction(ctx, func(tx repository.Tx) error {
		session, err := tx.Sessions().Get(ctx, identity.HashToken(rawToken))
		if err != nil {
			return common.ErrUnauthorized
		}
		if session.UserID != actor.UserID || session.TenantID != actor.TenantID {
			return common.ErrForbidden
		}
		if err := tx.Sessions().Revoke(ctx, session.TokenHash, s.clock.Now()); err != nil {
			return err
		}
		return s.appendAudit(ctx, tx, actor, AuditInput{Action: "session.logout", ObjectType: "user", ObjectID: actor.UserID, Result: "succeeded", Details: map[string]any{"issued_at": session.IssuedAt}})
	})
}

func (s *Service) SetUserActive(ctx context.Context, actor Actor, userID string, active bool) error {
	if err := ensureContext(ctx); err != nil {
		return err
	}
	if err := actor.Require(identity.RoleCommander); err != nil {
		return err
	}
	if actor.UserID == userID && !active {
		return fmt.Errorf("cannot deactivate current commander: %w", common.ErrConflict)
	}
	return s.store.WithinTransaction(ctx, func(tx repository.Tx) error {
		user, err := tx.Users().Get(ctx, actor.TenantID, userID)
		if err != nil {
			return err
		}
		if user.Role == identity.RoleCommander && !active {
			return fmt.Errorf("commander deactivation requires transfer: %w", common.ErrConflict)
		}
		if err := tx.Users().SetActive(ctx, actor.TenantID, userID, active, s.clock.Now()); err != nil {
			return err
		}
		if !active {
			if err := ensureContext(ctx); err != nil {
				return err
			}
			return nil
		}
		return s.appendAudit(ctx, tx, actor, AuditInput{Action: "user.active.change", ObjectType: "user", ObjectID: userID, Result: "succeeded", Details: map[string]any{"active": active}})
	})
}

func (s *Service) CleanupIdentity(ctx context.Context) (int64, error) {
	if err := ensureContext(ctx); err != nil {
		return 0, err
	}
	now := s.clock.Now()
	return transactionResult(ctx, s.store, func(tx repository.Tx) (int64, error) {
		count, err := tx.Sessions().DeleteExpired(ctx, now)
		if err != nil && !errors.Is(err, common.ErrNotFound) {
			return 0, err
		}
		return count, nil
	})
}
