package account

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type testUsers map[string]User

func (r testUsers) Create(_ context.Context, user User) error {
	if _, exists := r[user.Email]; exists {
		return ErrEmailInUse
	}
	r[user.Email] = user
	return nil
}

func (r testUsers) FindByEmail(_ context.Context, email string) (User, error) {
	user, found := r[email]
	if !found {
		return User{}, ErrUserNotFound
	}
	return user, nil
}

func TestAccountLifecycle(t *testing.T) {
	repo := testUsers{}
	const secret = "a-test-key-with-at-least-32-bytes"
	const password = "correct horse battery staple"
	svc, err := New(repo, secret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	first, err := svc.Register(ctx, " Test@example.org ", password)
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Register(ctx, "other@example.org", password)
	if err != nil || second.UserID == first.UserID {
		t.Fatalf("second account = %v, error = %v", second.UserID, err)
	}
	firstHash := repo["test@example.org"].PasswordHash
	if len(firstHash) != saltSize+hashSize || bytes.Equal(firstHash, repo["other@example.org"].PasswordHash) ||
		bytes.Contains(firstHash, []byte(password)) {
		t.Fatal("stored credentials must have a distinct salt and hash")
	}
	if _, err := svc.Register(ctx, "test@example.org", password); !errors.Is(err, ErrEmailInUse) {
		t.Fatalf("duplicate registration error = %v", err)
	}
	if _, err := svc.Login(ctx, "test@example.org", "wrong"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong password error = %v", err)
	}
	session, err := svc.Login(ctx, "TEST@example.org", password)
	if err != nil || session.UserID != first.UserID || session.ExpiresIn != 3600 {
		t.Fatalf("login = %v, error = %v", session.UserID, err)
	}
	claims := &jwt.RegisteredClaims{}
	token, err := jwt.ParseWithClaims(session.AccessToken, claims, func(*jwt.Token) (any, error) { return []byte(secret), nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer("go-learn-auth"), jwt.WithAudience("go-learn-api"), jwt.WithExpirationRequired())
	if err != nil || !token.Valid || claims.Subject != first.UserID {
		t.Fatalf("JWT subject = %q, error = %v", claims.Subject, err)
	}
}
