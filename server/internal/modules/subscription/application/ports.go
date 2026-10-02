package application

import (
	"errors"
	"sparkpilot/server/internal/modules/subscription/domain"
	"time"
)

var (
	ErrAdminRequired     = errors.New("需要管理员权限")
	ErrInvalidPackage    = errors.New("套餐参数无效")
	ErrOfferNotFound     = errors.New("套餐活动不存在或当前不可领取")
	ErrAlreadyClaimed    = errors.New("该套餐活动已经领取过")
	ErrSubscriptionEnded = errors.New("套餐尚未生效或已到期")
)

type Repository interface {
	Status(ownerID string, now time.Time) (domain.Status, error)
	ListOffers(ownerID string, now time.Time) ([]domain.Offer, error)
	Claim(ownerID, offerID string, now time.Time) (domain.Entitlement, error)
	CreateOffer(adminID string, input domain.CreateOffer, now time.Time) (domain.Offer, error)
	Grant(adminID string, input domain.DirectGrant, now time.Time) (domain.Entitlement, error)
	HasActive(ownerID string, at time.Time) (bool, error)
	ReserveDailyTargets(ownerID, douyinUID string, requested int, at time.Time) (domain.Allowance, error)
	DailyTargetUsage(ownerID, douyinUID string, at time.Time) (used, limit int, unlimited bool, err error)
}
