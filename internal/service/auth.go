package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"cli-login-system/internal/config"
	"cli-login-system/internal/model"
	"cli-login-system/internal/security"
	"cli-login-system/internal/store"

	"github.com/go-sql-driver/mysql"
	"github.com/pquerna/otp"
)

var (
	ErrUserExists         = errors.New("user already exists")
	ErrInvalidCredentials = errors.New("invalid username or password")
	ErrAccountLocked      = errors.New("account is locked")
	ErrSessionExpired     = errors.New("session expired")
	ErrMFARequired        = errors.New("mfa code required")
	ErrMFAInvalid         = errors.New("invalid mfa code")
	ErrNoActiveSession    = errors.New("no active session")
)

type AuthService struct {
	db  *sql.DB
	cfg config.Config
}

func NewAuthService(db *sql.DB, cfg config.Config) *AuthService {
	return &AuthService{db: db, cfg: cfg}
}

func (s *AuthService) Register(ctx context.Context, username, password string) error {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return fmt.Errorf("username and password are required")
	}

	hash, err := security.HashPassword(password)
	if err != nil {
		return err
	}

	_, err = s.db.ExecContext(ctx, `INSERT INTO users (username, password_hash) VALUES (?, ?)`, username, hash)
	if err != nil {
		var mysqlErr *mysql.MySQLError
		if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
			return ErrUserExists
		}
		return err
	}
	return nil
}

type LoginResult struct {
	User         *model.User
	SessionToken string
	Session      *model.Session
	MFARequired  bool
	MFASecret    string
	QRCodeURL    string
}

func (s *AuthService) Login(ctx context.Context, username, password, mfaCode string) (*LoginResult, error) {
	result := &LoginResult{}
	err := storeTx(s.db, ctx, func(tx *sql.Tx) error {
		user, err := getUserForUpdate(ctx, tx, username)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrInvalidCredentials
			}
			return err
		}

		if user.LockedUntil != nil && user.LockedUntil.After(time.Now()) {
			return fmt.Errorf("%w until %s", ErrAccountLocked, user.LockedUntil.Format(time.RFC3339))
		}

		if err := security.VerifyPassword(user.PasswordHash, password); err != nil {
			if err := incrementFailedAttempts(ctx, tx, user.ID, s.cfg.LockoutThreshold, s.cfg.LockoutDuration); err != nil {
				return err
			}
			return ErrInvalidCredentials
		}

		if user.MFAEnabled {
			if strings.TrimSpace(mfaCode) == "" {
				return ErrMFARequired
			}
			if user.MFASecret == nil || !security.ValidateTOTP(*user.MFASecret, mfaCode) {
				if err := incrementFailedAttempts(ctx, tx, user.ID, s.cfg.LockoutThreshold, s.cfg.LockoutDuration); err != nil {
					return err
				}
				return ErrMFAInvalid
			}
		}

		now := time.Now().UTC()
		token, tokenHash, err := generateSessionToken()
		if err != nil {
			return err
		}
		expiresAt := now.Add(s.cfg.SessionTimeout)
		if _, err := tx.ExecContext(ctx, `UPDATE users
			SET failed_attempts = 0, locked_until = NULL, last_login_at = ?
			WHERE id = ?`, now, user.ID); err != nil {
			return err
		}
		var sessionID int64
		insertResult, err := tx.ExecContext(ctx, `INSERT INTO sessions (user_id, token_hash, expires_at)
			VALUES (?, ?, ?)`, user.ID, tokenHash, expiresAt)
		if err != nil {
			return err
		}
		sessionID, err = insertResult.LastInsertId()
		if err != nil {
			return err
		}
		result.User = user
		result.SessionToken = token
		result.Session = &model.Session{ID: sessionID, UserID: user.ID, TokenHash: tokenHash, ExpiresAt: expiresAt, CreatedAt: now}
		return nil
	})
	return result, err
}

func (s *AuthService) CurrentUser(ctx context.Context, sessionToken string) (*model.User, *model.Session, error) {
	if strings.TrimSpace(sessionToken) == "" {
		return nil, nil, ErrNoActiveSession
	}
	tokenHash := hashToken(sessionToken)
	row := s.db.QueryRowContext(ctx, `SELECT u.id, u.username, u.password_hash, u.mfa_enabled, u.mfa_secret, u.created_at, u.last_login_at, u.failed_attempts, u.locked_until,
		s.id, s.user_id, s.token_hash, s.expires_at, s.revoked_at, s.created_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.revoked_at IS NULL`, tokenHash)

	var (
		user        model.User
		mfaSecret   sql.NullString
		lastLoginAt sql.NullTime
		lockedUntil sql.NullTime
		session     model.Session
		revokedAt   sql.NullTime
	)
	if err := row.Scan(
		&user.ID,
		&user.Username,
		&user.PasswordHash,
		&user.MFAEnabled,
		&mfaSecret,
		&user.CreatedAt,
		&lastLoginAt,
		&user.FailedAttempts,
		&lockedUntil,
		&session.ID,
		&session.UserID,
		&session.TokenHash,
		&session.ExpiresAt,
		&revokedAt,
		&session.CreatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, ErrNoActiveSession
		}
		return nil, nil, err
	}
	user.MFASecret = store.ScanNullableString(mfaSecret)
	user.LastLoginAt = store.ScanNullableTime(lastLoginAt)
	user.LockedUntil = store.ScanNullableTime(lockedUntil)
	session.RevokedAt = store.ScanNullableTime(revokedAt)
	if time.Now().UTC().After(session.ExpiresAt) {
		_, _ = s.db.ExecContext(ctx, `UPDATE sessions SET revoked_at = NOW() WHERE id = ?`, session.ID)
		return nil, nil, ErrSessionExpired
	}
	return &user, &session, nil
}

func (s *AuthService) Logout(ctx context.Context, sessionToken string) error {
	if strings.TrimSpace(sessionToken) == "" {
		return ErrNoActiveSession
	}
	_, err := s.db.ExecContext(ctx, `UPDATE sessions SET revoked_at = NOW() WHERE token_hash = ? AND revoked_at IS NULL`, hashToken(sessionToken))
	if err != nil {
		return err
	}
	return nil
}

func (s *AuthService) Enable2FA(ctx context.Context, sessionToken string) (*otp.Key, error) {
	user, _, err := s.CurrentUser(ctx, sessionToken)
	if err != nil {
		return nil, err
	}
	secret, err := security.GenerateTOTPSecret(user.Username, s.cfg.TOTPIssuer)
	if err != nil {
		return nil, err
	}
	return secret, nil
}

func (s *AuthService) Confirm2FA(ctx context.Context, sessionToken, secret string) error {
	user, _, err := s.CurrentUser(ctx, sessionToken)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE users SET mfa_secret = ?, mfa_enabled = TRUE WHERE id = ?`, secret, user.ID)
	return err
}

func (s *AuthService) Disable2FA(ctx context.Context, sessionToken string) error {
	user, _, err := s.CurrentUser(ctx, sessionToken)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE users SET mfa_secret = NULL, mfa_enabled = FALSE WHERE id = ?`, user.ID)
	return err
}

func (s *AuthService) GetUserBySession(ctx context.Context, sessionToken string) (*model.User, *model.Session, error) {
	return s.CurrentUser(ctx, sessionToken)
}

func (s *AuthService) listUserDetails(user *model.User, session *model.Session) map[string]string {
	_ = session
	return map[string]string{}
}

func storeTx(db *sql.DB, ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func getUserForUpdate(ctx context.Context, tx *sql.Tx, username string) (*model.User, error) {
	row := tx.QueryRowContext(ctx, `SELECT id, username, password_hash, mfa_enabled, mfa_secret, created_at, last_login_at, failed_attempts, locked_until
		FROM users WHERE username = ? FOR UPDATE`, strings.TrimSpace(username))
	var (
		user        model.User
		mfaSecret   sql.NullString
		lastLoginAt sql.NullTime
		lockedUntil sql.NullTime
	)
	if err := row.Scan(&user.ID, &user.Username, &user.PasswordHash, &user.MFAEnabled, &mfaSecret, &user.CreatedAt, &lastLoginAt, &user.FailedAttempts, &lockedUntil); err != nil {
		return nil, err
	}
	user.MFASecret = store.ScanNullableString(mfaSecret)
	user.LastLoginAt = store.ScanNullableTime(lastLoginAt)
	user.LockedUntil = store.ScanNullableTime(lockedUntil)
	return &user, nil
}

func incrementFailedAttempts(ctx context.Context, tx *sql.Tx, userID int64, threshold int, lockoutDuration time.Duration) error {
	minutes := int(lockoutDuration.Minutes())
	if minutes < 1 {
		minutes = 1
	}
	_, err := tx.ExecContext(ctx, `UPDATE users SET failed_attempts = failed_attempts + 1,
		locked_until = CASE WHEN failed_attempts + 1 >= ? THEN DATE_ADD(NOW(), INTERVAL ? MINUTE) ELSE locked_until END
		WHERE id = ?`, threshold, minutes, userID)
	return err
}

func generateSessionToken() (string, string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	token := base64.RawURLEncoding.EncodeToString(buf)
	return token, hashToken(token), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
