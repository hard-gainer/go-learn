package api

import (
	"errors"
	"net/http"
	"regexp"
	"strings"

	authv1 "gateway/auth/v1"

	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc/metadata"
)

var userIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

type Authorization struct {
	key    []byte
	parser *jwt.Parser
}

func NewAuthorization(secret string) (*Authorization, error) {
	if len(secret) < 32 {
		return nil, errors.New("JWT_SECRET must contain at least 32 bytes")
	}
	return &Authorization{
		key: []byte(secret),
		parser: jwt.NewParser(jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer("go-learn-auth"),
			jwt.WithAudience("go-learn-api"), jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithStrictDecoding()),
	}, nil
}

func (a *Authorization) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		values := r.Header.Values("Authorization")
		if len(values) == 1 {
			scheme, raw, _ := strings.Cut(values[0], " ")
			if strings.EqualFold(scheme, "Bearer") && raw != "" && len(raw) <= 4096 {
				claims := &jwt.RegisteredClaims{}
				token, err := a.parser.ParseWithClaims(raw, claims, func(*jwt.Token) (any, error) { return a.key, nil })
				if err == nil && token.Valid && userIDPattern.MatchString(claims.Subject) {
					ctx := metadata.NewOutgoingContext(r.Context(), metadata.Pairs("user-id", claims.Subject))
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
			}
		}
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeError(w, http.StatusUnauthorized, "missing or invalid access token")
	})
}

func RegisterAuthRoutes(mux *http.ServeMux, client authv1.AuthServiceClient) {
	mux.HandleFunc("POST /auth/register", authHandler(client, true))
	mux.HandleFunc("POST /auth/login", authHandler(client, false))
}

func authHandler(client authv1.AuthServiceClient, register bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var request authv1.Credentials
		if err := decodeJSON(http.MaxBytesReader(w, r.Body, 8<<10), &request); err != nil {
			writeBodyError(w, err)
			return
		}
		var session *authv1.Session
		var err error
		statusCode := http.StatusOK
		if register {
			statusCode = http.StatusCreated
			session, err = client.Register(r.Context(), &request)
		} else {
			session, err = client.Login(r.Context(), &request)
		}
		if err != nil {
			writeRPCError(w, r, "authenticate account", err)
			return
		}
		WriteJSON(w, statusCode, map[string]any{
			"user_id": session.GetUserId(), "access_token": session.GetAccessToken(),
			"token_type": "Bearer", "expires_in": session.GetExpiresIn(),
		})
	}
}
