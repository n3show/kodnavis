package auth

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/kodnavis/kodnavis/internal/store"
	"golang.org/x/crypto/argon2"
)

type testRepository struct {
	user           store.User
	findErr        error
	createErr      error
	created        int
	revoked        int
	session        store.Session
	findSessionErr error
	rotated        bool
	newHash        string
	revokeAll      bool
	replacedHash   []byte
	onRotate       func()
}

func (r *testRepository) FindUser(context.Context, string) (store.User, error) {
	return r.user, r.findErr
}

func (r *testRepository) CreateUser(
	_ context.Context,
	email, hash, role string,
) (store.User, error) {
	if r.createErr != nil {
		return store.User{}, r.createErr
	}
	r.created++
	r.user = store.User{ID: "user-id", Email: email, PasswordHash: hash, Role: role, Active: true}
	return r.user, nil
}

func (r *testRepository) RotateSession(
	_ context.Context,
	_ string,
	_ []byte,
	_ time.Time,
	_ string,
	_ string,
	replacingTokenHash []byte,
	passwordHash string,
	revokeAll bool,
) (string, error) {
	r.rotated = true
	r.replacedHash = replacingTokenHash
	r.newHash = passwordHash
	r.revokeAll = revokeAll
	if r.onRotate != nil {
		r.onRotate()
	}
	return "session-id", nil
}

func (r *testRepository) FindSession(context.Context, []byte) (store.Session, error) {
	return r.session, r.findSessionErr
}

func TestCurrentMapsOnlyMissingSessionsToUnauthorized(t *testing.T) {
	service, err := NewService(
		&testRepository{findSessionErr: store.ErrSessionNotFound},
		"01234567890123456789012345678901",
		slog.New(slog.NewJSONHandler(io.Discard, nil)),
	)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = service.Current(context.Background(), "missing")
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("missing session error = %v, want unauthorized", err)
	}
	databaseErr := errors.New("database unavailable")
	service.repo = &testRepository{findSessionErr: databaseErr}
	_, _, err = service.Current(context.Background(), "token")
	if !errors.Is(err, databaseErr) || errors.Is(err, ErrUnauthorized) {
		t.Fatalf("database error = %v, want preserved infrastructure error", err)
	}
}

func (r *testRepository) RevokeSession(context.Context, []byte) error {
	r.revoked++
	return nil
}

func TestPasswordHashVerification(t *testing.T) {
	hash, err := hashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	valid, upgrade := verifyPassword(hash, "correct horse battery staple")
	if !valid || upgrade {
		t.Fatalf("current hash verification = (%v, %v), want (true, false)", valid, upgrade)
	}
	valid, _ = verifyPassword(hash, "wrong password")
	if valid {
		t.Fatal("wrong password verified")
	}
	if valid, _ := verifyPassword("invalid", "password"); valid {
		t.Fatal("malformed hash verified")
	}
}

func TestLoginUniformFailure(t *testing.T) {
	for _, test := range []struct {
		name    string
		user    store.User
		findErr error
	}{
		{name: "unknown account", findErr: store.ErrUserNotFound},
		{name: "inactive account", user: store.User{Active: false}},
		{
			name: "malformed stored hash",
			user: store.User{Active: true, PasswordHash: "unsupported"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := &testRepository{user: test.user, findErr: test.findErr}
			service, err := NewService(
				repo,
				"01234567890123456789012345678901",
				slog.New(slog.NewJSONHandler(io.Discard, nil)),
			)
			if err != nil {
				t.Fatal(err)
			}
			_, err = service.Login(
				context.Background(),
				"x@example.com",
				"bad-password",
				"",
				"",
				"",
			)
			if err == nil || err.Error() != "invalid email or password" {
				t.Fatalf("login error = %v, want uniform credential error", err)
			}
		})
	}
}

func TestSignupNormalizesEmailAndMapsDuplicate(t *testing.T) {
	repo := &testRepository{}
	service, err := NewService(
		repo,
		"01234567890123456789012345678901",
		slog.New(slog.NewJSONHandler(io.Discard, nil)),
	)
	if err != nil {
		t.Fatal(err)
	}
	created, err := service.Signup(
		context.Background(),
		" Student@Example.com ",
		"correct horse battery staple",
	)
	if err != nil {
		t.Fatalf("Signup() error = %v", err)
	}
	if repo.user.Email != "student@example.com" || repo.user.Role != "student" ||
		created.Email != repo.user.Email {
		t.Fatalf("created account = %+v", repo.user)
	}
	if valid, _ := verifyPassword(repo.user.PasswordHash, "correct horse battery staple"); !valid {
		t.Fatal("created password hash did not verify")
	}

	repo.createErr = store.ErrEmailAlreadyExists
	if _, err := service.Signup(
		context.Background(),
		"student@example.com",
		"correct horse battery staple",
	); !errors.Is(err, ErrEmailAlreadyExists) {
		t.Fatalf("duplicate Signup() error = %v, want ErrEmailAlreadyExists", err)
	}
}

func TestLoginUpgradesPasswordAndRotatesSessions(t *testing.T) {
	salt := []byte("0123456789abcdef")
	key := argon2.IDKey([]byte("correct horse battery staple"), salt, 1, 8*1024, 1, 32)
	legacyHash := fmt.Sprintf(
		"$argon2id$v=19$m=8192,t=1,p=1$%s$%s",
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	)
	repo := &testRepository{
		user: store.User{
			ID:           "user-id",
			Email:        "student@example.com",
			PasswordHash: legacyHash,
			Role:         "student",
			Active:       true,
		},
	}
	service, err := NewService(
		repo,
		"01234567890123456789012345678901",
		slog.New(slog.NewJSONHandler(io.Discard, nil)),
	)
	if err != nil {
		t.Fatal(err)
	}
	repo.onRotate = func() {
		if len(service.hashGate) != 1 {
			t.Errorf(
				"hash semaphore occupancy = %d, want 1 during rehash and rotation",
				len(service.hashGate),
			)
		}
	}
	result, err := service.Login(
		context.Background(),
		"student@example.com",
		"correct horse battery staple",
		"",
		"",
		"old-session-token",
	)
	if err != nil {
		t.Fatalf("login with legacy hash: %v", err)
	}
	if result.SessionID != "session-id" || !repo.rotated || !repo.revokeAll {
		t.Fatalf("session rotation = (%q, %v, %v)", result.SessionID, repo.rotated, repo.revokeAll)
	}
	valid, upgrade := verifyPassword(repo.newHash, "correct horse battery staple")
	if !valid || upgrade {
		t.Fatalf("stored upgraded hash verification = (%v, %v)", valid, upgrade)
	}
}

func TestCSRFTokenIsSessionBound(t *testing.T) {
	service, err := NewService(
		&testRepository{},
		"01234567890123456789012345678901",
		slog.New(slog.NewJSONHandler(io.Discard, nil)),
	)
	if err != nil {
		t.Fatal(err)
	}
	token := service.CSRF("session-a")
	if !service.VerifyCSRF("session-a", token) {
		t.Fatal("valid CSRF token rejected")
	}
	if service.VerifyCSRF("session-b", token) {
		t.Fatal("CSRF token accepted for a different session")
	}
}
