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
	ErrOfferWithdrawn    = errors.New("套餐活动已经撤回")
	ErrOfferEnded        = errors.New("套餐活动已经结束，无需撤回")
	ErrAlreadyClaimed    = errors.New("该套餐活动已经领取过")
	ErrSubscriptionEnded = errors.New("套餐尚未生效或已到期")
	ErrCodeRequired      = errors.New("未识别到卡密，请检查后重新粘贴")
	ErrMultipleCodes     = errors.New("一次只能兑换一个卡密")
	ErrCodeNotFound      = errors.New("卡密不存在")
	ErrCodeUsed          = errors.New("卡密已被使用")
	ErrCodeRevoked       = errors.New("卡密已作废")
	ErrCodeAlreadyOwned  = errors.New("该卡密已由当前账号兑换，无需重复操作")
	ErrRedemptionTooLong = errors.New("兑换内容不能超过4096个字符")
	ErrTierInUse         = errors.New("该套餐档位已有发放记录、活动或卡密引用，请改为停用")
)

type Repository interface {
	Status(ownerID string, now time.Time) (domain.Status, error)
	ListEntitlements(ownerID string, filter domain.EntitlementFilter, now time.Time) (domain.EntitlementPage, error)
	ListOffers(ownerID string, now time.Time) ([]domain.Offer, error)
	Claim(ownerID, offerID string, now time.Time) (domain.Entitlement, error)
	CreateOffer(adminID string, input domain.CreateOffer, now time.Time) (domain.Offer, error)
	ListAdminOffers(adminID string, filter domain.AdminOfferFilter, now time.Time) (domain.AdminOfferPage, error)
	AdminOffer(adminID, offerID string, now time.Time) (domain.AdminOffer, error)
	ListOfferClaims(adminID, offerID string, filter domain.OfferClaimFilter, now time.Time) (domain.OfferClaimPage, error)
	RenameOffer(adminID, offerID, name string, now time.Time) (domain.AdminOffer, error)
	WithdrawOffer(adminID, offerID, reason string, now time.Time) (domain.AdminOffer, error)
	Grant(adminID string, input domain.DirectGrant, now time.Time) (domain.Entitlement, error)
	ListAdminEntitlements(adminID string, filter domain.AdminEntitlementFilter, now time.Time) (domain.AdminEntitlementPage, error)
	HasActive(ownerID string, at time.Time) (bool, error)
	ReserveDailyTargets(ownerID, douyinUID, runID string, requested int, at time.Time) (domain.Allowance, error)
	BeginTargetSend(runID, conversationID string, at time.Time) error
	FinishTargetSend(runID, conversationID, outcome string, at time.Time) error
	DailyTargetUsage(ownerID, douyinUID string, at time.Time) (used, limit int, unlimited bool, err error)
	DailyDouyinTargetUsage(ownerID, douyinUID string, at time.Time) (int, error)
	ListQuotaLedger(ownerID string, limit, offset int) (domain.QuotaLedgerPage, error)
	ListAdminQuotaLedger(adminID string, filter domain.AdminQuotaLedgerFilter) (domain.QuotaLedgerPage, error)
	GrantPermanentQuota(adminID string, input domain.QuotaGrant, now time.Time) (domain.QuotaStatus, error)
	BulkQuotaGrantEstimate(adminID string) (int, error)
	BulkGrantPermanentQuota(adminID string, input domain.BulkQuotaGrant, now time.Time) (domain.BulkGrantResult, error)
	QuotaSettings(adminID string) ([]domain.DailyQuotaSetting, error)
	ScheduleDailyQuota(adminID string, limit int, effectiveMode string, now time.Time) (domain.DailyQuotaSetting, error)
	BulkGrantEstimate(adminID string) (int, error)
	BulkGrant(adminID string, input domain.BulkGrant, now time.Time) (domain.BulkGrantResult, error)
	ListLongTerm(adminID string, filter domain.LongTermAuthorizationFilter) (domain.LongTermAuthorizationPage, error)
	GrantLongTerm(adminID, targetAccount, note string, now time.Time) (domain.LongTermAuthorization, error)
	RevokeLongTerm(adminID, targetAccount, reason string, now time.Time) error
	GenerateQuotaCodes(adminID string, amount, count int, codes []string, now time.Time) ([]domain.QuotaRedemptionCode, error)
	ListQuotaCodes(adminID string, filter domain.QuotaCodeFilter) (domain.QuotaCodePage, error)
	RevealQuotaCodes(adminID string, ids []string) ([]domain.QuotaRedemptionCode, error)
	QuotaCodeMessage(adminID, id string) (string, error)
	RevokeQuotaCode(adminID, id string, now time.Time) error
	RedeemQuotaCode(ownerID, code string, now time.Time) (domain.QuotaRedemptionResult, error)
	GenerateRedemptionCodes(adminID string, durationDays, count int, codes []string, now time.Time) ([]domain.RedemptionCode, error)
	ListRedemptionCodes(adminID string, filter domain.RedemptionCodeFilter) (domain.RedemptionCodePage, error)
	RevealRedemptionCodes(adminID string, ids []string) ([]domain.RedemptionCode, error)
	RedemptionCodeMessage(adminID, id string) (string, error)
	RevokeRedemptionCode(adminID, id string, now time.Time) error
	RedeemCode(ownerID, code string, now time.Time) (domain.RedemptionResult, error)
}
