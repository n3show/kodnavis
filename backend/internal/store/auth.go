package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kodnavis/kodnavis/internal/store/dbgen"
)

var (
	ErrUserNotFound       = errors.New("user not found")
	ErrSessionNotFound    = errors.New("session not found")
	ErrEmailAlreadyExists = errors.New("email already exists")
)

type AuthRepository struct {
	pool    *pgxpool.Pool
	queries *dbgen.Queries
}

type User struct {
	ID           string
	Email        string
	PasswordHash string
	Role         string
	Active       bool
}

type Session struct {
	ID     string
	UserID string
	Email  string
	Role   string
	Active bool
}

func NewAuthRepository(pool *pgxpool.Pool) *AuthRepository {
	return &AuthRepository{pool: pool, queries: dbgen.New(pool)}
}

func (r *AuthRepository) FindUser(ctx context.Context, email string) (User, error) {
	user, err := r.queries.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrUserNotFound
		}
		return User{}, fmt.Errorf("find user: %w", err)
	}
	return User{
		ID:           uuidFromPg(user.ID).String(),
		Email:        user.Email,
		PasswordHash: user.PasswordHash,
		Role:         user.Role,
		Active:       user.IsActive,
	}, nil
}

func (r *AuthRepository) CreateUser(
	ctx context.Context,
	email, hash, role string,
) (User, error) {
	user, err := r.queries.CreateUser(ctx, dbgen.CreateUserParams{
		Email:        email,
		PasswordHash: hash,
		Role:         role,
	})
	if err != nil {
		var pgError *pgconn.PgError
		if errors.As(err, &pgError) && pgError.Code == "23505" &&
			pgError.ConstraintName == "users_email_lower_uq" {
			return User{}, ErrEmailAlreadyExists
		}
		return User{}, fmt.Errorf("create user: %w", err)
	}
	return User{
		ID:           uuidFromPg(user.ID).String(),
		Email:        user.Email,
		PasswordHash: user.PasswordHash,
		Role:         user.Role,
		Active:       user.IsActive,
	}, nil
}

func (r *AuthRepository) UpdatePassword(ctx context.Context, id, hash string) error {
	if err := r.queries.UpdateUserPassword(ctx, dbgen.UpdateUserPasswordParams{
		ID:           pgUUID(id),
		PasswordHash: hash,
	}); err != nil {
		return fmt.Errorf("update password hash: %w", err)
	}
	return nil
}

func (r *AuthRepository) RotateSession(
	ctx context.Context,
	userID string,
	tokenHash []byte,
	expiresAt time.Time,
	ip, userAgent string,
	replacingTokenHash []byte,
	passwordHash string,
	revokeAll bool,
) (string, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("begin session rotation: %w", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	queries := r.queries.WithTx(tx)
	if passwordHash != "" {
		if err := queries.UpdateUserPassword(ctx, dbgen.UpdateUserPasswordParams{
			ID:           pgUUID(userID),
			PasswordHash: passwordHash,
		}); err != nil {
			return "", fmt.Errorf("update password hash: %w", err)
		}
	}
	if revokeAll {
		if err := queries.DeleteUserSessions(ctx, pgUUID(userID)); err != nil {
			return "", fmt.Errorf("revoke user sessions: %w", err)
		}
	} else if len(replacingTokenHash) > 0 {
		if err := queries.DeleteSessionByHashForUser(
			ctx,
			dbgen.DeleteSessionByHashForUserParams{
				TokenHash: replacingTokenHash,
				UserID:    pgUUID(userID),
			},
		); err != nil {
			return "", fmt.Errorf("revoke replaced session: %w", err)
		}
	}
	row, err := queries.CreateSession(ctx, dbgen.CreateSessionParams{
		UserID:    pgUUID(userID),
		TokenHash: tokenHash,
		ExpiresAt: pgtype.Timestamptz{Time: expiresAt, Valid: true},
		Ip:        ip,
		UserAgent: pgText(userAgent),
	})
	if err != nil {
		return "", fmt.Errorf("create session: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("commit session rotation: %w", err)
	}
	return uuidFromPg(row.ID).String(), nil
}

func (r *AuthRepository) FindSession(ctx context.Context, tokenHash []byte) (Session, error) {
	session, err := r.queries.GetSessionByHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Session{}, ErrSessionNotFound
		}
		return Session{}, fmt.Errorf("find session: %w", err)
	}
	return Session{
		ID:     uuidFromPg(session.SessionID).String(),
		UserID: uuidFromPg(session.UserID).String(),
		Email:  session.Email,
		Role:   session.Role,
		Active: session.IsActive,
	}, nil
}

func (r *AuthRepository) RevokeSession(ctx context.Context, tokenHash []byte) error {
	if err := r.queries.DeleteSessionByHash(ctx, tokenHash); err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	return nil
}

func (r *AuthRepository) RevokeUserSessions(ctx context.Context, userID string) error {
	if err := r.queries.DeleteUserSessions(ctx, pgUUID(userID)); err != nil {
		return fmt.Errorf("revoke user sessions: %w", err)
	}
	return nil
}

func (r *AuthRepository) DeleteExpiredSessions(ctx context.Context) (int64, error) {
	deleted, err := r.queries.DeleteExpiredSessions(ctx)
	if err != nil {
		return 0, fmt.Errorf("delete expired sessions: %w", err)
	}
	return deleted, nil
}

func pgUUID(value string) pgtype.UUID {
	parsed, err := uuid.Parse(value)
	if err != nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: parsed, Valid: true}
}

func uuidFromPg(value pgtype.UUID) uuid.UUID {
	return uuid.UUID(value.Bytes)
}

func pgText(value string) pgtype.Text {
	return pgtype.Text{String: value, Valid: value != ""}
}
