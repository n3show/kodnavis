package auth

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/kodnavis/kodnavis/internal/store"
)

type testRepository struct {
	user    store.User
	findErr error
	created int
	revoked int
	updated int
	session store.Session
}

func (r *testRepository) FindUser(context.Context, string) (store.User, error) {
	return r.user, r.findErr
}

func (r *testRepository) CreateUser(
	_ context.Context,
	email, hash, role string,
) (store.User, error) {
	r.created++
	r.user = store.User{ID: "user-id", Email: email, PasswordHash: hash, Role: role, Active: true}
	return r.user, nil
}

func (r *testRepository) UpdatePassword(context.Context, string, string) error {
	r.updated++
	return nil
}

func (r *testRepository) CreateSession(
	context.Context,
	string,
	[]byte,
	time.Time,
	string,
	string,
) (string, error) {
	return "session-id", nil
}

func (r *testRepository) FindSession(context.Context, []byte) (store.Session, error) {
	return r.session, nil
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
			_, err = service.Login(context.Background(), "x@example.com", "bad-password", "", "")
			if err == nil || err.Error() != "invalid email or password" {
				t.Fatalf("login error = %v, want uniform credential error", err)
			}
		})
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
