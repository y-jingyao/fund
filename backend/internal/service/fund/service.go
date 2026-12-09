// Package fund 基金档案管理服务。
package fund

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"fundapp/internal/datasource/eastmoney"
	"fundapp/internal/model"

	"gorm.io/gorm"
)

var (
	ErrNotFound        = errors.New("fund not found")
	ErrDuplicate       = errors.New("基金已存在")
	ErrCodeNotFound    = errors.New("无法识别该基金代码")
	ErrHasTransactions = errors.New("该基金存在交易记录，不能删除，可归档")
)

type Service struct {
	db     *gorm.DB
	em     *eastmoney.Client
	// fundcode 列表缓存（用于按代码查名称/类型）
	codeCache map[string]eastmoney.FundBasic
	codeCacheAt time.Time
}

func New(db *gorm.DB, em *eastmoney.Client) *Service {
	return &Service{db: db, em: em, codeCache: map[string]eastmoney.FundBasic{}}
}

// SearchByCode 按基金代码查询基本信息（不创建基金）。
// 主源 fundcode 列表；失败时降级 jbgk 基本概况页。
func (s *Service) SearchByCode(ctx context.Context, code string) (*eastmoney.FundBasic, error) {
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return nil, fmt.Errorf("基金代码应为 6 位数字")
	}
	if basic, ok := s.codeCache[code]; ok && time.Since(s.codeCacheAt) < 24*time.Hour {
		b := basic
		return &b, nil
	}
	list, err := s.em.FetchFundCodeSearch(ctx)
	if err == nil {
		s.codeCache = map[string]eastmoney.FundBasic{}
		for _, f := range list {
			s.codeCache[f.Code] = f
		}
		s.codeCacheAt = time.Now()
		if basic, ok := s.codeCache[code]; ok {
			b := basic
			return &b, nil
		}
		return nil, ErrCodeNotFound
	}
	// 冗余源：jbgk 基本概况页
	profile, err2 := s.em.FetchFundProfile(ctx, code)
	if err2 != nil || profile == nil || profile.Name == "" {
		return nil, err // 返回主源错误
	}
	return &eastmoney.FundBasic{Code: code, Name: profile.Name, FundType: profile.FundType}, nil
}

// CreateInput 添加基金入参。
type CreateInput struct {
	Code         string `json:"code"`
	UserCategory string `json:"user_category"` // 可选，缺省按官方类型推断
	UserAlias    string `json:"user_alias"`
	Remark       string `json:"remark"`
}

// Create 通过基金代码自动识别并创建基金档案。
func (s *Service) Create(ctx context.Context, in CreateInput) (*model.Fund, error) {
	in.Code = strings.TrimSpace(in.Code)

	// 查重
	var existing model.Fund
	if err := s.db.WithContext(ctx).Where("fund_code = ?", in.Code).First(&existing).Error; err == nil {
		return nil, ErrDuplicate
	}

	// 从 fundcode 列表识别名称与官方类型
	basic, err := s.SearchByCode(ctx, in.Code)
	if err != nil {
		return nil, err
	}
	// 支持 A/B/C 等份额类别；无法识别时留空（不阻塞添加）
	shareClass := eastmoney.DetectShareClass(basic.Name)

	// 抓取基本概况（公司/成立日期/业绩基准），失败不阻塞创建
	profile, _ := s.em.FetchFundProfile(ctx, in.Code)

	// 基金经理（pingzhongdata）
	manager := ""
	if pz, err := s.em.FetchPingZhongData(ctx, in.Code); err == nil && len(pz.Managers) > 0 {
		manager = strings.Join(pz.Managers, "、")
	}

	fundType := basic.FundType
	if profile != nil && profile.FundType != "" {
		fundType = profile.FundType
	}

	category := in.UserCategory
	if category == "" {
		category = InferCategory(fundType)
	}

	f := &model.Fund{
		FundCode:      in.Code,
		FundName:      basic.Name,
		FundType:      fundType,
		ShareClass:    shareClass,
		UserCategory:  category,
		UserAlias:     in.UserAlias,
		Remark:        in.Remark,
		SpecialRule:   eastmoney.IsSpecialRule(fundType),
		Status:        model.FundStatusActive,
	}
	if profile != nil {
		f.FundCompany = profile.Company
		f.EstablishDate = profile.EstablishDate
		f.Benchmark = profile.Benchmark
		if manager == "" && len(profile.Managers) > 0 {
			manager = strings.Join(profile.Managers, "、")
		}
	}
	f.FundManager = manager

	if err := s.db.WithContext(ctx).Create(f).Error; err != nil {
		return nil, err
	}
	return f, nil
}

// InferCategory 根据官方类型推断用户分类。
func InferCategory(fundType string) string {
	switch {
	case strings.Contains(fundType, "货币"):
		return model.CategoryMoney
	case strings.Contains(fundType, "债券"):
		return model.CategoryBond
	case strings.Contains(fundType, "股票"):
		return model.CategoryStock
	default:
		return model.CategoryHybrid
	}
}

// List 查询基金列表（含归档）。
func (s *Service) List(ctx context.Context, includeArchived bool) ([]model.Fund, error) {
	var funds []model.Fund
	q := s.db.WithContext(ctx).Order("fund_code")
	if !includeArchived {
		q = q.Where("status = ?", model.FundStatusActive)
	}
	if err := q.Find(&funds).Error; err != nil {
		return nil, err
	}
	return funds, nil
}

// Get 按 ID 查询。
func (s *Service) Get(ctx context.Context, id uint) (*model.Fund, error) {
	var f model.Fund
	if err := s.db.WithContext(ctx).First(&f, id).Error; err != nil {
		return nil, ErrNotFound
	}
	return &f, nil
}

// UpdateInput 可编辑字段（不允许覆盖官方资料）。
type UpdateInput struct {
	UserCategory   *string `json:"user_category"`
	UserAlias      *string `json:"user_alias"`
	Remark         *string `json:"remark"`
	DividendMethod *string `json:"dividend_method"` // cash / reinvest
}

// Update 编辑用户自定义字段。
func (s *Service) Update(ctx context.Context, id uint, in UpdateInput) (*model.Fund, error) {
	f, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if in.UserCategory != nil {
		if !validCategory(*in.UserCategory) {
			return nil, fmt.Errorf("无效分类")
		}
		f.UserCategory = *in.UserCategory
	}
	if in.UserAlias != nil {
		f.UserAlias = *in.UserAlias
	}
	if in.Remark != nil {
		f.Remark = *in.Remark
	}
	if in.DividendMethod != nil {
		if *in.DividendMethod != model.DividendCash && *in.DividendMethod != model.DividendReinvest {
			return nil, fmt.Errorf("分红方式仅支持 cash / reinvest")
		}
		f.DividendMethod = *in.DividendMethod
	}
	if err := s.db.WithContext(ctx).Save(f).Error; err != nil {
		return nil, err
	}
	return f, nil
}

func validCategory(c string) bool {
	switch c {
	case model.CategoryMoney, model.CategoryBond, model.CategoryHybrid, model.CategoryStock:
		return true
	}
	return false
}

// Archive 归档基金（保留交易记录）。
func (s *Service) Archive(ctx context.Context, id uint) error {
	return s.db.WithContext(ctx).Model(&model.Fund{}).Where("id = ?", id).
		Update("status", model.FundStatusArchived).Error
}

// Restore 恢复归档基金。
func (s *Service) Restore(ctx context.Context, id uint) error {
	return s.db.WithContext(ctx).Model(&model.Fund{}).Where("id = ?", id).
		Update("status", model.FundStatusActive).Error
}

// Delete 删除基金（有交易记录的基金拒绝删除）。
func (s *Service) Delete(ctx context.Context, id uint) error {
	var count int64
	if err := s.db.WithContext(ctx).Model(&model.Transaction{}).
		Where("fund_id = ? AND deleted_at IS NULL AND status != ?", id, model.TxStatusCancelled).
		Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return ErrHasTransactions
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("fund_id = ?", id).Delete(&model.FundNav{}).Error; err != nil {
			return err
		}
		if err := tx.Where("fund_id = ?", id).Delete(&model.OpeningBalance{}).Error; err != nil {
			return err
		}
		if err := tx.Where("fund_id = ?", id).Delete(&model.FundDividend{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.Fund{}, id).Error
	})
}

// RefreshProfile 从数据源刷新官方资料（公司/经理/类型/成立日期/基准）。
func (s *Service) RefreshProfile(ctx context.Context, f *model.Fund) error {
	profile, err := s.em.FetchFundProfile(ctx, f.FundCode)
	if err == nil && profile != nil {
		if profile.Company != "" {
			f.FundCompany = profile.Company
		}
		if profile.EstablishDate != "" {
			f.EstablishDate = profile.EstablishDate
		}
		if profile.FundType != "" {
			f.FundType = profile.FundType
		}
		if profile.Benchmark != "" {
			f.Benchmark = profile.Benchmark
		}
		if len(profile.Managers) > 0 {
			f.FundManager = strings.Join(profile.Managers, "、")
		}
	}
	if pz, err := s.em.FetchPingZhongData(ctx, f.FundCode); err == nil && len(pz.Managers) > 0 {
		f.FundManager = strings.Join(pz.Managers, "、")
	}
	return s.db.WithContext(ctx).Save(f).Error
}
