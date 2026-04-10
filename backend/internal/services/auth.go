package services

import (
	"chatpdf/backend/internal/database"
	"chatpdf/backend/internal/models"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// ─── JWT ─────────────────────────────────────────────────────────────────────

type Claims struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
	jwt.RegisteredClaims
}

func jwtSecret() []byte {
	s := os.Getenv("JWT_SECRET")
	if s == "" {
		s = "changeme-please-set-JWT_SECRET"
	}
	return []byte(s)
}

func GenerateToken(user *models.User) (string, error) {
	claims := Claims{
		UserID: user.ID,
		Email:  user.Email,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(7 * 24 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(jwtSecret())
}

func ValidateToken(tokenStr string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return jwtSecret(), nil
	})
	if err != nil {
		return nil, err
	}
	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, fmt.Errorf("invalid token")
	}
	return claims, nil
}

// ─── Auth Service ─────────────────────────────────────────────────────────────

type AuthService struct{}

func NewAuthService() *AuthService { return &AuthService{} }

func (s *AuthService) Register(ctx context.Context, email, password, name string) (*models.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || password == "" {
		return nil, fmt.Errorf("email and password are required")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	user := &models.User{
		ID:           uuid.New().String(),
		Email:        email,
		Name:         name,
		Provider:     "local",
		PasswordHash: string(hash),
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}

	_, err = database.Pool.Exec(ctx, `
		INSERT INTO users (id, email, name, avatar_url, password_hash, provider, provider_id, created_at, updated_at)
		VALUES ($1, $2, $3, '', $4, 'local', '', $5, $6)
	`, user.ID, user.Email, user.Name, user.PasswordHash, user.CreatedAt, user.UpdatedAt)
	if err != nil {
		if strings.Contains(err.Error(), "unique") {
			return nil, fmt.Errorf("email already registered")
		}
		return nil, fmt.Errorf("create user: %w", err)
	}
	return user, nil
}

func (s *AuthService) Login(ctx context.Context, email, password string) (*models.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	user, err := s.GetByEmail(ctx, email)
	if err != nil {
		return nil, fmt.Errorf("invalid email or password")
	}
	if user.Provider != "local" {
		return nil, fmt.Errorf("this account uses %s login", user.Provider)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, fmt.Errorf("invalid email or password")
	}
	return user, nil
}

func (s *AuthService) GetByID(ctx context.Context, id string) (*models.User, error) {
	user := &models.User{}
	var plan string
	err := database.Pool.QueryRow(ctx, `
		SELECT id, email, name, avatar_url, provider, provider_id, password_hash,
		       COALESCE(plan, 'free'), plan_expires_at, created_at, updated_at
		FROM users WHERE id = $1
	`, id).Scan(
		&user.ID, &user.Email, &user.Name, &user.AvatarURL,
		&user.Provider, &user.ProviderID, &user.PasswordHash,
		&plan, &user.PlanExpiresAt,
		&user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("user not found")
	}
	user.Plan = models.Plan(plan)
	return user, nil
}

func (s *AuthService) GetByEmail(ctx context.Context, email string) (*models.User, error) {
	user := &models.User{}
	var plan string
	err := database.Pool.QueryRow(ctx, `
		SELECT id, email, name, avatar_url, provider, provider_id, password_hash,
		       COALESCE(plan, 'free'), plan_expires_at, created_at, updated_at
		FROM users WHERE email = $1
	`, email).Scan(
		&user.ID, &user.Email, &user.Name, &user.AvatarURL,
		&user.Provider, &user.ProviderID, &user.PasswordHash,
		&plan, &user.PlanExpiresAt,
		&user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("user not found")
	}
	user.Plan = models.Plan(plan)
	return user, nil
}

// GetUserPlan returns the plan for a given userID. Returns PlanFree for guests or missing users.
func (s *AuthService) GetUserPlan(ctx context.Context, userID string) models.Plan {
	if userID == "" {
		return models.PlanFree
	}
	var plan string
	err := database.Pool.QueryRow(ctx,
		`SELECT COALESCE(plan, 'free') FROM users WHERE id = $1`, userID,
	).Scan(&plan)
	if err != nil {
		return models.PlanFree
	}
	return models.Plan(plan)
}

// SetUserPlan updates the plan (and optional expiry) for a user.
func (s *AuthService) SetUserPlan(ctx context.Context, userID string, plan models.Plan, expiresAt *time.Time) error {
	_, err := database.Pool.Exec(ctx,
		`UPDATE users SET plan = $1, plan_expires_at = $2, updated_at = NOW() WHERE id = $3`,
		string(plan), expiresAt, userID,
	)
	return err
}

// UpsertGoogleUser creates or updates a user from Google OAuth info.
func (s *AuthService) UpsertGoogleUser(ctx context.Context, googleID, email, name, avatarURL string) (*models.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	now := time.Now()

	// Try to find by provider_id first, then by email
	user := &models.User{}
	var plan string
	err := database.Pool.QueryRow(ctx, `
		SELECT id, email, name, avatar_url, provider, provider_id, password_hash,
		       COALESCE(plan, 'free'), plan_expires_at, created_at, updated_at
		FROM users WHERE (provider = 'google' AND provider_id = $1) OR email = $2
		LIMIT 1
	`, googleID, email).Scan(
		&user.ID, &user.Email, &user.Name, &user.AvatarURL,
		&user.Provider, &user.ProviderID, &user.PasswordHash,
		&plan, &user.PlanExpiresAt,
		&user.CreatedAt, &user.UpdatedAt,
	)
	user.Plan = models.Plan(plan)

	if err != nil {
		// New user
		user = &models.User{
			ID:         uuid.New().String(),
			Email:      email,
			Name:       name,
			AvatarURL:  avatarURL,
			Provider:   "google",
			ProviderID: googleID,
			CreatedAt:  now,
			UpdatedAt:  now,
		}
		_, err = database.Pool.Exec(ctx, `
			INSERT INTO users (id, email, name, avatar_url, password_hash, provider, provider_id, created_at, updated_at)
			VALUES ($1, $2, $3, $4, '', 'google', $5, $6, $7)
		`, user.ID, user.Email, user.Name, user.AvatarURL, user.ProviderID, user.CreatedAt, user.UpdatedAt)
		if err != nil {
			return nil, fmt.Errorf("create google user: %w", err)
		}
	} else {
		// Update existing user
		_, _ = database.Pool.Exec(ctx, `
			UPDATE users SET name=$1, avatar_url=$2, provider='google', provider_id=$3, updated_at=$4
			WHERE id=$5
		`, name, avatarURL, googleID, now, user.ID)
		user.Name = name
		user.AvatarURL = avatarURL
	}
	return user, nil
}

// ─── Google OAuth ─────────────────────────────────────────────────────────────

type googleUserInfo struct {
	Sub     string `json:"sub"`
	Email   string `json:"email"`
	Name    string `json:"name"`
	Picture string `json:"picture"`
}

func GoogleOAuthURL(state string) string {
	clientID := os.Getenv("GOOGLE_CLIENT_ID")
	redirectURI := googleRedirectURI()
	params := url.Values{
		"client_id":     {clientID},
		"redirect_uri":  {redirectURI},
		"response_type": {"code"},
		"scope":         {"openid email profile"},
		"state":         {state},
		"access_type":   {"offline"},
	}
	return "https://accounts.google.com/o/oauth2/v2/auth?" + params.Encode()
}

func ExchangeGoogleCode(ctx context.Context, code string) (*googleUserInfo, error) {
	clientID := os.Getenv("GOOGLE_CLIENT_ID")
	clientSecret := os.Getenv("GOOGLE_CLIENT_SECRET")
	redirectURI := googleRedirectURI()

	// Exchange code for token
	resp, err := http.PostForm("https://oauth2.googleapis.com/token", url.Values{
		"code":          {code},
		"client_id":     {clientID},
		"client_secret": {clientSecret},
		"redirect_uri":  {redirectURI},
		"grant_type":    {"authorization_code"},
	})
	if err != nil {
		return nil, fmt.Errorf("token exchange: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	var tokenResp struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if err := json.Unmarshal(body, &tokenResp); err != nil || tokenResp.AccessToken == "" {
		return nil, fmt.Errorf("token parse: %s", body)
	}

	// Get user info
	req, _ := http.NewRequestWithContext(ctx, "GET", "https://www.googleapis.com/oauth2/v3/userinfo", nil)
	req.Header.Set("Authorization", "Bearer "+tokenResp.AccessToken)
	infoResp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("userinfo: %w", err)
	}
	defer infoResp.Body.Close()
	infoBody, _ := io.ReadAll(infoResp.Body)

	var info googleUserInfo
	if err := json.Unmarshal(infoBody, &info); err != nil {
		return nil, fmt.Errorf("userinfo parse: %w", err)
	}
	return &info, nil
}

func googleRedirectURI() string {
	if u := os.Getenv("GOOGLE_REDIRECT_URI"); u != "" {
		return u
	}
	return "http://localhost:8080/api/auth/google/callback"
}
