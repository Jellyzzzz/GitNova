package mysql

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Jellyzzzz/GitNova/backend/internal/pat"
	"gorm.io/gorm"
)

type PATStore struct {
	db *gorm.DB
}

func NewPATStore(db *gorm.DB) *PATStore {
	return &PATStore{db: db}
}
func (s *PATStore) Create(ctx context.Context, item *pat.Token) error {
	if err := s.db.WithContext(ctx).Create(item).Error; err != nil {
		return fmt.Errorf("create PAT: %w", err)
	}
	return nil
}

func (s *PATStore) FindByHash(ctx context.Context, hash string) (*pat.Token, error) {
	var item pat.Token
	err := s.db.WithContext(ctx).Where("token_hash = ?", hash).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, pat.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find PAT: %w", err)
	}

	return &item, nil
}

func (s *PATStore) ListByUser(ctx context.Context, userID int64) ([]pat.Token, error) {
	items := make([]pat.Token, 0)
	err := s.db.WithContext(ctx).Where("user_id = ?", userID).Order("created_at DESC").Find(&items).Error

	if err != nil {
		return nil, fmt.Errorf("list PATs: %w", err)
	}

	return items, nil
}

func (s *PATStore) Revoke(ctx context.Context, userID int64, id string) (bool, error) {
	now := time.Now().UTC()
	result := s.db.WithContext(ctx).Model(&pat.Token{}).
		Where("id = ? AND user_id = ? AND revoked_at IS NULL", id, userID).
		Update("revoked_at", now)
	if result.Error != nil {
		return false, fmt.Errorf("revoke PAT: %w", result.Error)
	}

	return result.RowsAffected == 1, nil
}
