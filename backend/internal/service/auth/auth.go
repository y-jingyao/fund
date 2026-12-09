// Package auth 提供单一管理员登录认证：bcrypt 密码哈希、
// 服务端会话（Token 仅存 SHA-256 哈希）、登录失败限流。
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"fundapp/internal/model"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

var ErrInvalidCredentials = errors.New("invalid username or password")

type Service struct {
	db     *gorm.DB
	ttl    time.Duration
	mu     sync.Mutex
	fails  map[string]*failRecord // 登录失败限流（按 IP+用户名）
}

type failRecord struct {
	count    int
	lockedTo time.Time
}

const (
	maxFails    = 5
	lockMinutes = 5
)

func New(db *gorm.DB, ttlHours int) *Service {
	return &Service{db: db, ttl: time.Duration(ttlHours) * time.Hour, fails: map[string]*failRecord{}}
}

// EnsureAdmin 首次启动：无管理员时用环境变量提供的账号密码创建。
func (s *Service) EnsureAdmin(ctx context.Context, username, password string) error {
	var count int64
	if err := s.db.WithContext(ctx).Model(&model.AdminUser{}).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	if username == "" || password == "" {
		return fmt.Errorf("no admin user exists and FUN_ADMIN_USERNAME/FUN_ADMIN_PASSWORD not set")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.db.WithContext(ctx).Create(&model.AdminUser{Username: username, PasswordHash: string(hash)}).Error
}

// Login 校验账号密码，成功后返回明文 Token（仅此一次返回）。
func (s *Service) Login(ctx context.Context, username, password, clientIP string) (string, error) {
	key := clientIP + "|" + username
	s.mu.Lock()
	rec := s.fails[key]
	if rec != nil && time.Now().Before(rec.lockedTo) {
		s.mu.Unlock()
		return "", fmt.Errorf("too many failed attempts, try again after %s", rec.lockedTo.Format("15:04:05"))
	}
	s.mu.Unlock()

	fail := func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		r := s.fails[key]
		if r == nil {
			r = &failRecord{}
			s.fails[key] = r
		}
		r.count++
		if r.count >= maxFails {
			r.lockedTo = time.Now().Add(lockMinutes * time.Minute)
			r.count = 0
		}
		return ErrInvalidCredentials
	}

	var user model.AdminUser
	err := s.db.WithContext(ctx).Where("username = ?", username).First(&user).Error
	if err != nil {
		return "", fail()
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return "", fail()
	}

	// 成功：清除失败记录，创建会话
	s.mu.Lock()
	delete(s.fails, key)
	s.mu.Unlock()

	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return "", err
	}
	token := hex.EncodeToString(tokenBytes)
	sess := model.Session{
		TokenHash:   hashToken(token),
		AdminUserID: user.ID,
		ExpiresAt:   time.Now().Add(s.ttl),
	}
	if err := s.db.WithContext(ctx).Create(&sess).Error; err != nil {
		return "", err
	}
	return token, nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Validate 校验会话 Token，返回管理员用户。
func (s *Service) Validate(ctx context.Context, token string) (*model.AdminUser, error) {
	if token == "" {
		return nil, ErrInvalidCredentials
	}
	var sess model.Session
	err := s.db.WithContext(ctx).Where("token_hash = ?", hashToken(token)).First(&sess).Error
	if err != nil || sess.ExpiresAt.Before(time.Now()) {
		return nil, ErrInvalidCredentials
	}
	var user model.AdminUser
	if err := s.db.WithContext(ctx).First(&user, sess.AdminUserID).Error; err != nil {
		return nil, ErrInvalidCredentials
	}
	return &user, nil
}

// Logout 删除会话。
func (s *Service) Logout(ctx context.Context, token string) error {
	return s.db.WithContext(ctx).Where("token_hash = ?", hashToken(token)).Delete(&model.Session{}).Error
}

// ChangePassword 修改密码（需验证旧密码），并清除该用户全部会话。
func (s *Service) ChangePassword(ctx context.Context, userID uint, oldPassword, newPassword string) error {
	var user model.AdminUser
	if err := s.db.WithContext(ctx).First(&user, userID).Error; err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(oldPassword)) != nil {
		return ErrInvalidCredentials
	}
	if len(newPassword) < 8 {
		return fmt.Errorf("new password must be at least 8 characters")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&user).Update("password_hash", string(hash)).Error; err != nil {
			return err
		}
		return tx.Where("admin_user_id = ?", userID).Delete(&model.Session{}).Error
	})
}

// ChangeUsername 修改账号名（需唯一）。会话与密码不受影响。
func (s *Service) ChangeUsername(ctx context.Context, userID uint, newUsername string) error {
	newUsername = strings.TrimSpace(newUsername)
	if len(newUsername) < 2 || len(newUsername) > 32 {
		return fmt.Errorf("账号名长度需为 2-32 个字符")
	}
	var count int64
	if err := s.db.WithContext(ctx).Model(&model.AdminUser{}).
		Where("username = ? AND id != ?", newUsername, userID).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("账号名已存在")
	}
	return s.db.WithContext(ctx).Model(&model.AdminUser{}).
		Where("id = ?", userID).Update("username", newUsername).Error
}

// CleanupExpired 清理过期会话。
func (s *Service) CleanupExpired(ctx context.Context) error {
	return s.db.WithContext(ctx).Where("expires_at < ?", time.Now()).Delete(&model.Session{}).Error
}
