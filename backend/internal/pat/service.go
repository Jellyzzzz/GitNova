package pat

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Jellyzzzz/GitNova/backend/internal/identity"
	"github.com/google/uuid"
)

var (
	ErrInvalidToken = errors.New("invalid personal access token")
	ErrInvalidInput = errors.New("invalid personal access token input")
	ErrNotFound     = errors.New("personal access token not found")
)

type Scope string

const (
	ScopeRead  Scope = "read"
	ScopeWrite Scope = "write"
)

func (s Scope) Allows(write bool) bool {
	return s == ScopeWrite || (!write && s == ScopeRead)
}

// Never serialize the verifier.
// The raw PAT is returned only once by Create.
type Token struct {
	ID        string     `gorm:"type:char(36);primaryKey" json:"id"`
	UserID    int64      `gorm:"not null" json:"-"`
	Name      string     `gorm:"not null" json:"name"`
	TokenHash string     `gorm:"column:token_hash;not null" json:"-"`
	Scope     Scope      `gorm:"not null" json:"scope"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt time.Time  `json:"expires_at"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
}

func (Token) TableName() string {
	return "personal_access_tokens"
}

type Store interface {
	Create(context.Context, *Token) error
	FindByHash(context.Context, string) (*Token, error)
	ListByUser(context.Context, int64) ([]Token, error)
	Revoke(context.Context, int64, string) (bool, error)
}
type Users interface {
	FindUserByID(context.Context, int64) (*identity.User, error)
}
type Service struct {
	store Store
	users Users
}

func NewService(store Store, users Users) *Service {
	return &Service{
		store: store,
		users: users,
	}
}

const prefix = "gnp_"
const lifetime = 90 * 24 * time.Hour

func newSecret() (string, error) {
	data := make([]byte, 32)

	if _, err := rand.Read(data); err != nil {
		return "", err
	}

	return prefix + base64.RawURLEncoding.EncodeToString(data), nil
}
func validSecret(raw string) bool {
	if len(raw) != len(prefix)+43 ||
		!strings.HasPrefix(raw, prefix) {
		return false
	}

	encoded := strings.TrimPrefix(raw, prefix)
	data, err := base64.RawURLEncoding.DecodeString(encoded)

	return err == nil &&
		len(data) == 32 &&
		base64.RawURLEncoding.EncodeToString(data) == encoded
}

func hashSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func (s *Service) Create(ctx context.Context, userID int64, name string, scope Scope) (Token, string, error) {
	name = strings.TrimSpace(name)

	if userID <= 0 ||
		name == "" ||
		len(name) > 100 ||
		strings.ContainsAny(name, "\r\n\x00") ||
		(scope != ScopeRead && scope != ScopeWrite) {
		return Token{}, "", ErrInvalidInput
	}

	user, err := s.users.FindUserByID(ctx, userID)

	if errors.Is(err, identity.ErrUserNotFound) {
		return Token{}, "", identity.ErrUnauthenticated
	}

	if user.DisabledAt != nil || user.EmailVerifiedAt == nil {
		return Token{}, "", identity.ErrUnauthenticated
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Token{}, "", fmt.Errorf("generate PAT id: %w", err)
	}
	raw, err := newSecret()
	if err != nil {
		return Token{}, "", fmt.Errorf("generate PAT secret: %w", err)
	}
	now := time.Now().UTC()

	record := Token{
		ID:        id.String(),
		UserID:    userID,
		Name:      name,
		TokenHash: hashSecret(raw),
		Scope:     scope,
		CreatedAt: now,
		ExpiresAt: now.Add(lifetime),
	}
	if err := s.store.Create(ctx, &record); err != nil {
		return Token{}, "", fmt.Errorf("persist PAT: %w", err)
	}

	return record, raw, nil
}

// Authenticate requires HTTP Basic's username
// to match the PAT owner.
func (s *Service) Authenticate(ctx context.Context, username, raw string) (*identity.User, *Token, error) {
	if username == "" || !validSecret(raw) {
		return nil, nil, ErrInvalidToken
	}
	record, err := s.store.FindByHash(ctx, hashSecret(raw))
	if errors.Is(err, ErrNotFound) {
		return nil, nil, ErrInvalidToken
	}
	if err != nil {
		return nil, nil, fmt.Errorf("lookup PAT: %w", err)
	}
	if record.RevokedAt != nil ||
		!time.Now().Before(record.ExpiresAt) {
		return nil, nil, ErrInvalidToken
	}
	user, err := s.users.FindUserByID(ctx, record.UserID)

	if errors.Is(err, identity.ErrUserNotFound) {
		return nil, nil, ErrInvalidToken
	}
	if err != nil {
		return nil, nil, fmt.Errorf("load PAT user: %w", err)
	}
	if user.Username != username ||
		user.DisabledAt != nil ||
		user.EmailVerifiedAt == nil {
		return nil, nil, ErrInvalidToken
	}

	return user, record, nil
}
func (s *Service) List(ctx context.Context, userID int64) ([]Token, error) {
	if userID <= 0 {
		return nil, identity.ErrUnauthenticated
	}

	return s.store.ListByUser(ctx, userID)
}
func (s *Service) Revoke(ctx context.Context, userID int64, id string) error {
	parsed, err := uuid.Parse(id)

	if err != nil || parsed.String() != id {
		return ErrNotFound
	}
	ok, err := s.store.Revoke(ctx, userID, id)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}

	return nil
}
