package account

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/argon2"
)

var (
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrInvalidInput       = errors.New("provide an email and a password of 12–128 characters")
	ErrEmailInUse         = errors.New("email is already registered")
	ErrUserNotFound       = errors.New("user not found")
)

const saltSize = 16
const hashSize = 32

type User struct {
	ID           string
	Email        string
	PasswordHash []byte
}

type UserRepository interface {
	Create(context.Context, User) error
	FindByEmail(context.Context, string) (User, error)
}

type Session struct {
	UserID      string
	AccessToken string
	ExpiresIn   int64
}

type Service struct {
	users    UserRepository
	key      []byte
	tokenTTL time.Duration
	hashSlot chan struct{}
}

func New(users UserRepository, secret string, ttl time.Duration) (*Service, error) {
	if len(secret) < 32 {
		return nil, errors.New("JWT_SECRET must contain at least 32 bytes")
	}
	if ttl < time.Second {
		return nil, errors.New("JWT_TTL must be at least one second")
	}
	return &Service{users: users, key: []byte(secret), tokenTTL: ttl, hashSlot: make(chan struct{}, 4)}, nil
}

func (s *Service) Register(ctx context.Context, email, password string) (Session, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || len(email) > 254 ||
		!validPassword(password) || utf8.RuneCountInString(password) < 12 {
		return Session{}, ErrInvalidInput
	}

	id := make([]byte, 16)
	salt := make([]byte, saltSize)
	if _, err := rand.Read(id); err != nil {
		return Session{}, fmt.Errorf("generate user ID: %w", err)
	}
	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80
	if _, err := rand.Read(salt); err != nil {
		return Session{}, fmt.Errorf("generate password salt: %w", err)
	}

	hash, err := s.hashPassword(ctx, password, salt)
	if err != nil {
		return Session{}, err
	}
	user := User{
		ID:    fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:]),
		Email: email, PasswordHash: append(salt, hash...),
	}
	if err := s.users.Create(ctx, user); err != nil {
		return Session{}, err
	}
	return s.issueToken(user.ID)
}

func (s *Service) Login(ctx context.Context, email, password string) (Session, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if len(email) > 254 || strings.ContainsRune(email, 0) || !validPassword(password) {
		return Session{}, ErrInvalidCredentials
	}
	user, err := s.users.FindByEmail(ctx, email)
	if errors.Is(err, ErrUserNotFound) {
		user.PasswordHash = make([]byte, saltSize+hashSize)
	} else if err != nil {
		return Session{}, err
	}
	if len(user.PasswordHash) != saltSize+hashSize {
		return Session{}, errors.New("stored password hash has invalid length")
	}

	hash, err := s.hashPassword(ctx, password, user.PasswordHash[:saltSize])
	if err != nil {
		return Session{}, err
	}
	if subtle.ConstantTimeCompare(hash, user.PasswordHash[saltSize:]) != 1 || user.ID == "" {
		return Session{}, ErrInvalidCredentials
	}
	return s.issueToken(user.ID)
}

func validPassword(password string) bool {
	return len(password) <= 512 && utf8.ValidString(password) && utf8.RuneCountInString(password) <= 128
}

func (s *Service) hashPassword(ctx context.Context, password string, salt []byte) ([]byte, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case s.hashSlot <- struct{}{}:
		defer func() { <-s.hashSlot }()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	hash := argon2.IDKey([]byte(password), salt, 2, 19*1024, 1, hashSize)
	return hash, ctx.Err()
}

func (s *Service) issueToken(userID string) (Session, error) {
	now := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Issuer: "go-learn-auth", Audience: jwt.ClaimStrings{"go-learn-api"}, Subject: userID,
		IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(s.tokenTTL)),
	})
	signed, err := token.SignedString(s.key)
	if err != nil {
		return Session{}, fmt.Errorf("sign access token: %w", err)
	}
	return Session{UserID: userID, AccessToken: signed, ExpiresIn: int64(s.tokenTTL / time.Second)}, nil
}
