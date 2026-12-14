package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/kodnavis/kodnavis/internal/store"
	"golang.org/x/crypto/argon2"
)

const (
	passwordMemory      uint32 = 64 * 1024
	passwordIterations  uint32 = 3
	passwordParallelism uint8  = 1
	passwordSaltLength         = 16
	passwordKeyLength          = 32
	sessionLifetime            = 30 * 24 * time.Hour
	hashSlots                  = 4
)

var (
	ErrHashCapacity       = errors.New("password hashing capacity reached")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrUnauthorized       = errors.New("unauthorized")
	ErrForbidden          = errors.New("forbidden")
	ErrEmailAlreadyExists = errors.New("email already exists")
)

type Repository interface {
	FindUser(ctx context.Context, email string) (store.User, error)
	CreateUser(ctx context.Context, email, hash, role string) (store.User, error)
	RotateSession(
		ctx context.Context,
		userID string,
		tokenHash []byte,
		expiresAt time.Time,
		ip string,
		userAgent string,
		replacingTokenHash []byte,
		passwordHash string,
		revokeAll bool,
	) (string, error)
	FindSession(ctx context.Context, tokenHash []byte) (store.Session, error)
	RevokeSession(ctx context.Context, tokenHash []byte) error
}

type Service struct {
	repo     Repository
	csrfKey  []byte
	logger   *slog.Logger
	dummy    string
	hashGate chan struct{}
}

type User struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

type LoginResult struct {
	Token     string
	SessionID string
	User      User
}

func NewService(
	repo Repository,
	csrfSecret string,
	logger *slog.Logger,
) (*Service, error) {
	if logger == nil {
		logger = slog.Default()
	}
	dummy, err := hashPassword("not-a-real-user-password")
	if err != nil {
		return nil, fmt.Errorf("create dummy password hash: %w", err)
	}
	return &Service{
		repo:     repo,
		csrfKey:  []byte(csrfSecret),
		logger:   logger,
		dummy:    dummy,
		hashGate: make(chan struct{}, hashSlots),
	}, nil
}

func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, passwordSaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate password salt: %w", err)
	}
	key := argon2.IDKey(
		[]byte(password),
		salt,
		passwordIterations,
		passwordMemory,
		passwordParallelism,
		passwordKeyLength,
	)
	return fmt.Sprintf(
		"$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s",
		passwordMemory,
		passwordIterations,
		passwordParallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

func verifyPassword(encoded, password string) (bool, bool) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != "v=19" {
		return false, false
	}
	params := strings.Split(parts[3], ",")
	if len(params) != 3 {
		return false, false
	}
	memory, err := strconv.ParseUint(strings.TrimPrefix(params[0], "m="), 10, 32)
	if err != nil {
		return false, false
	}
	iterations, err := strconv.ParseUint(strings.TrimPrefix(params[1], "t="), 10, 32)
	if err != nil {
		return false, false
	}
	parallelism, err := strconv.ParseUint(strings.TrimPrefix(params[2], "p="), 10, 8)
	if err != nil || memory < 8*1024 || memory > 256*1024 || iterations == 0 ||
		iterations > 10 || parallelism == 0 || parallelism > 8 {
		return false, false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < 8 || len(salt) > 64 {
		return false, false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) < 16 || len(want) > 64 {
		return false, false
	}
	got := argon2.IDKey(
		[]byte(password),
		salt,
		uint32(iterations),
		uint32(memory),
		uint8(parallelism),
		uint32(len(want)),
	)
	valid := hmac.Equal(got, want)
	needsUpgrade := valid && (memory != uint64(passwordMemory) ||
		iterations != uint64(passwordIterations) ||
		parallelism != uint64(passwordParallelism) || len(salt) != passwordSaltLength ||
		len(want) != passwordKeyLength)
	return valid, needsUpgrade
}

func (s *Service) verifyLoginPassword(encoded, password string) (bool, bool) {
	valid, needsUpgrade := verifyPassword(encoded, password)
	if !valid {
		verifyPassword(s.dummy, password)
	}
	return valid, needsUpgrade
}

func (s *Service) acquireHash(ctx context.Context) (func(), error) {
	timer := time.NewTimer(250 * time.Millisecond)
	defer timer.Stop()
	select {
	case s.hashGate <- struct{}{}:
		return func() { <-s.hashGate }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return nil, ErrHashCapacity
	}
}

func (s *Service) Login(
	ctx context.Context,
	email, password, ip, agent string,
	replacingToken string,
) (LoginResult, error) {
	release, err := s.acquireHash(ctx)
	if err != nil {
		return LoginResult{}, err
	}
	defer release()

	user, findErr := s.repo.FindUser(ctx, NormalizeEmail(email))
	if findErr != nil && !errors.Is(findErr, store.ErrUserNotFound) {
		return LoginResult{}, fmt.Errorf("look up account: %w", findErr)
	}
	valid := false
	needsUpgrade := false
	if findErr == nil && user.Active {
		valid, needsUpgrade = s.verifyLoginPassword(user.PasswordHash, password)
	} else {
		s.verifyLoginPassword("", password)
	}
	if !valid {
		s.logger.WarnContext(ctx, "auth.login.failure", "reason", "invalid_credentials")
		return LoginResult{}, ErrInvalidCredentials
	}
	upgradedHash := ""
	if needsUpgrade {
		upgradedHash, err = hashPassword(password)
		if err != nil {
			return LoginResult{}, fmt.Errorf("upgrade password hash: %w", err)
		}
	}
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return LoginResult{}, fmt.Errorf("generate session token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(tokenBytes)
	var replacingTokenHash []byte
	if replacingToken != "" {
		replacingTokenHash = tokenHash(replacingToken)
	}
	sessionID, err := s.repo.RotateSession(
		ctx,
		user.ID,
		tokenHash(token),
		time.Now().Add(sessionLifetime),
		ip,
		agent,
		replacingTokenHash,
		upgradedHash,
		needsUpgrade,
	)
	if err != nil {
		return LoginResult{}, err
	}
	s.logger.InfoContext(ctx, "auth.login.success", "user_id", user.ID)
	return LoginResult{
		Token:     token,
		SessionID: sessionID,
		User:      User{ID: user.ID, Email: user.Email, Role: user.Role},
	}, nil
}

func tokenHash(token string) []byte {
	hash := sha256.Sum256([]byte(token))
	return hash[:]
}

func (s *Service) Current(ctx context.Context, token string) (User, string, error) {
	session, err := s.repo.FindSession(ctx, tokenHash(token))
	if errors.Is(err, store.ErrSessionNotFound) || (err == nil && !session.Active) {
		return User{}, "", ErrUnauthorized
	}
	if err != nil {
		return User{}, "", fmt.Errorf("load current session: %w", err)
	}
	return User{ID: session.UserID, Email: session.Email, Role: session.Role}, session.ID, nil
}

func (s *Service) AuthorizeRole(user User, requiredRole string) error {
	if user.Role != requiredRole {
		return ErrForbidden
	}
	return nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	if err := s.repo.RevokeSession(ctx, tokenHash(token)); err != nil {
		return err
	}
	s.logger.InfoContext(ctx, "auth.logout")
	return nil
}

func (s *Service) CSRF(sessionID string) string {
	mac := hmac.New(sha256.New, s.csrfKey)
	_, _ = mac.Write([]byte(sessionID))
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *Service) VerifyCSRF(sessionID, token string) bool {
	return hmac.Equal([]byte(s.CSRF(sessionID)), []byte(token))
}

func (s *Service) Signup(ctx context.Context, email, password string) (User, error) {
	release, err := s.acquireHash(ctx)
	if err != nil {
		return User{}, err
	}
	defer release()

	hash, err := hashPassword(password)
	if err != nil {
		return User{}, fmt.Errorf("hash signup password: %w", err)
	}
	created, err := s.repo.CreateUser(ctx, NormalizeEmail(email), hash, "student")
	if errors.Is(err, store.ErrEmailAlreadyExists) {
		s.logger.WarnContext(ctx, "auth.signup.failure", "reason", "email_exists")
		return User{}, ErrEmailAlreadyExists
	}
	if err != nil {
		return User{}, fmt.Errorf("create account: %w", err)
	}
	s.logger.InfoContext(ctx, "auth.signup.success", "user_id", created.ID)
	return User{ID: created.ID, Email: created.Email, Role: created.Role}, nil
}

func (s *Service) SeedAdmin(ctx context.Context, email, password string) (User, error) {
	release, err := s.acquireHash(ctx)
	if err != nil {
		return User{}, err
	}
	defer release()
	hash, err := hashPassword(password)
	if err != nil {
		return User{}, err
	}
	user, err := s.repo.CreateUser(ctx, NormalizeEmail(email), hash, "admin")
	if err != nil {
		return User{}, err
	}
	s.logger.InfoContext(ctx, "auth.admin.seeded", "user_id", user.ID)
	return User{ID: user.ID, Email: user.Email, Role: user.Role}, nil
}
