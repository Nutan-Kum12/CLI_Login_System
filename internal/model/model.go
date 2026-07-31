package model

import "time"

type User struct {
	ID             int64
	Username       string
	PasswordHash   string
	MFAEnabled     bool
	MFASecret      *string
	CreatedAt      time.Time
	LastLoginAt    *time.Time
	FailedAttempts int
	LockedUntil    *time.Time
}

type Session struct {
	ID        int64
	UserID    int64
	TokenHash string
	ExpiresAt time.Time
	RevokedAt *time.Time
	CreatedAt time.Time
}
