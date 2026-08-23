package middleware

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type contextKey string

const AuthUserContextKey contextKey = "auth_user"

type AuthMiddleware struct {
	JWTSecret string
	APIKeys   map[string]bool
}

type Claims struct {
	Username string `json:"username"`
	Role     string `json:"role"`
	jwt.RegisteredClaims
}

func NewAuthMiddleware(secret string, validAPIKeys []string) *AuthMiddleware {
	keysMap := make(map[string]bool)
	for _, k := range validAPIKeys {
		keysMap[k] = true
	}
	return &AuthMiddleware{
		JWTSecret: secret,
		APIKeys:   keysMap,
	}
}

func (a *AuthMiddleware) ValidateRequest(r *http.Request) (string, bool, string) {
	// 1. Check API Key
	apiKey := r.Header.Get("X-API-Key")
	if apiKey == "" {
		apiKey = r.URL.Query().Get("api_key")
	}
	if apiKey != "" {
		if a.APIKeys[apiKey] {
			return "apikey:" + apiKey, true, ""
		}
		return "", false, "Invalid API Key"
	}

	// 2. Check JWT Bearer Header
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		return "", false, "Missing Authorization header or X-API-Key"
	}

	parts := strings.Split(authHeader, " ")
	if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
		return "", false, "Invalid Authorization header format. Expected 'Bearer <token>'"
	}

	tokenStr := parts[1]
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return []byte(a.JWTSecret), nil
	})

	if err != nil || !token.Valid {
		return "", false, fmt.Errorf("invalid or expired JWT token: %v", err).Error()
	}

	return claims.Username, true, ""
}

func GenerateToken(username, role, secret string) (string, time.Time, error) {
	expirationTime := time.Now().Add(24 * time.Hour)
	claims := &Claims{
		Username: username,
		Role:     role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expirationTime),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    "mini-api-gateway",
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenStr, err := token.SignedString([]byte(secret))
	return tokenStr, expirationTime, err
}

func GetAuthUser(ctx context.Context) string {
	if val, ok := ctx.Value(AuthUserContextKey).(string); ok {
		return val
	}
	return "anonymous"
}
