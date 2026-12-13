package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"auth/internal/account"

	"github.com/jackc/pgx/v5/pgconn"
)

type Users struct{ DB *sql.DB }

func (r Users) Create(ctx context.Context, user account.User) error {
	_, err := r.DB.ExecContext(ctx, "INSERT INTO users (id, email, password_hash) VALUES ($1::uuid, $2, $3)", user.ID, user.Email, user.PasswordHash)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "users_email_key" {
			return account.ErrEmailInUse
		}
		return fmt.Errorf("insert user: %w", err)
	}
	return nil
}

func (r Users) FindByEmail(ctx context.Context, email string) (account.User, error) {
	var user account.User
	err := r.DB.QueryRowContext(ctx, "SELECT id::text, email, password_hash FROM users WHERE email = $1", email).
		Scan(&user.ID, &user.Email, &user.PasswordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return account.User{}, account.ErrUserNotFound
	}
	if err != nil {
		return account.User{}, fmt.Errorf("find user: %w", err)
	}
	return user, nil
}
