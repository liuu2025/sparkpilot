package application

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"
	"regexp"
	"sparkpilot/server/internal/modules/subscription/domain"
	"strings"
	"time"
)

type Service struct{ repository Repository }

func New(repository Repository) *Service { return &Service{repository: repository} }

func (s *Service) Status(ownerID string) (domain.Status, error) {
	return s.repository.Status(ownerID, time.Now())
}

func (s *Service) ListEntitlements(ownerID string, filter domain.EntitlementFilter) (domain.EntitlementPage, error) {
	if filter.Limit < 1 || filter.Limit > 100 || filter.Offset < 0 ||
		(filter.State != "" && filter.State != "active" && filter.State != "scheduled" && filter.State != "expired" && filter.State != "terminated") {
		return domain.EntitlementPage{}, ErrInvalidPackage
	}
	return s.repository.ListEntitlements(ownerID, filter, time.Now())
}

func (s *Service) ListOffers(ownerID string) ([]domain.Offer, error) {
	return s.repository.ListOffers(ownerID, time.Now())
}

func (s *Service) Claim(ownerID, offerID string) (domain.Entitlement, error) {
	if strings.TrimSpace(offerID) == "" {
		return domain.Entitlement{}, ErrOfferNotFound
	}
	return s.repository.Claim(ownerID, offerID, time.Now())
}

func (s *Service) CreateOffer(adminID string, input domain.CreateOffer) (domain.Offer, error) {
	if err := validate(input.ValidityType, input.DurationDays, input.FixedExpiresAt); err != nil ||
		strings.TrimSpace(input.Name) == "" || !input.ClaimEndAt.After(input.ClaimStartAt) ||
		(input.FixedExpiresAt != nil && !input.FixedExpiresAt.After(input.ClaimStartAt)) {
		return domain.Offer{}, ErrInvalidPackage
	}
	return s.repository.CreateOffer(adminID, input, time.Now())
}

func (s *Service) ListAdminOffers(adminID string, filter domain.AdminOfferFilter) (domain.AdminOfferPage, error) {
	if filter.Limit < 1 || filter.Limit > 100 || filter.Offset < 0 || len([]rune(filter.Query)) > 200 ||
		len([]rune(filter.TargetAccount)) > 100 || !validOfferState(filter.Status) {
		return domain.AdminOfferPage{}, ErrInvalidPackage
	}
	return s.repository.ListAdminOffers(adminID, filter, time.Now())
}

func (s *Service) AdminOffer(adminID, offerID string) (domain.AdminOffer, error) {
	if strings.TrimSpace(offerID) == "" {
		return domain.AdminOffer{}, ErrOfferNotFound
	}
	return s.repository.AdminOffer(adminID, offerID, time.Now())
}

func (s *Service) ListOfferClaims(adminID, offerID string, filter domain.OfferClaimFilter) (domain.OfferClaimPage, error) {
	if strings.TrimSpace(offerID) == "" || filter.Limit < 1 || filter.Limit > 100 || filter.Offset < 0 ||
		len([]rune(filter.Query)) > 200 || !validEntitlementState(filter.State) {
		return domain.OfferClaimPage{}, ErrInvalidPackage
	}
	return s.repository.ListOfferClaims(adminID, offerID, filter, time.Now())
}

func (s *Service) RenameOffer(adminID, offerID, name string) (domain.AdminOffer, error) {
	name = strings.TrimSpace(name)
	if strings.TrimSpace(offerID) == "" || name == "" || len([]rune(name)) > 100 {
		return domain.AdminOffer{}, ErrInvalidPackage
	}
	return s.repository.RenameOffer(adminID, offerID, name, time.Now())
}

func (s *Service) WithdrawOffer(adminID, offerID, reason string) (domain.AdminOffer, error) {
	reason = strings.TrimSpace(reason)
	if strings.TrimSpace(offerID) == "" || len([]rune(reason)) > 500 {
		return domain.AdminOffer{}, ErrInvalidPackage
	}
	return s.repository.WithdrawOffer(adminID, offerID, reason, time.Now())
}

func (s *Service) Grant(adminID string, input domain.DirectGrant) (domain.Entitlement, error) {
	if strings.TrimSpace(input.TargetAccount) == "" || validate(input.ValidityType, input.DurationDays, input.FixedExpiresAt) != nil {
		return domain.Entitlement{}, ErrInvalidPackage
	}
	return s.repository.Grant(adminID, input, time.Now())
}

func (s *Service) ListAdminEntitlements(adminID string, filter domain.AdminEntitlementFilter) (domain.AdminEntitlementPage, error) {
	if filter.Limit < 1 || filter.Limit > 100 || filter.Offset < 0 || len([]rune(filter.Query)) > 200 ||
		!validEntitlementState(filter.State) ||
		(filter.Source != "" && filter.Source != "admin_grant" && filter.Source != "offer_claim" && filter.Source != "redemption_code") {
		return domain.AdminEntitlementPage{}, ErrInvalidPackage
	}
	return s.repository.ListAdminEntitlements(adminID, filter, time.Now())
}

func validOfferState(value string) bool {
	return value == "" || value == "scheduled" || value == "claiming" || value == "ended" || value == "withdrawn"
}

func validEntitlementState(value string) bool {
	return value == "" || value == "active" || value == "scheduled" || value == "expired" || value == "terminated"
}

func (s *Service) HasActive(ownerID string, at time.Time) (bool, error) {
	return s.repository.HasActive(ownerID, at)
}

func (s *Service) ReserveDailyTargets(ownerID, douyinUID string, requested int, at time.Time) (domain.Allowance, error) {
	return s.repository.ReserveDailyTargets(ownerID, douyinUID, requested, at)
}

func (s *Service) DailyTargetUsage(ownerID, douyinUID string, at time.Time) (used, limit int, unlimited bool, err error) {
	return s.repository.DailyTargetUsage(ownerID, douyinUID, at)
}

func (s *Service) GenerateRedemptionCodes(adminID string, input domain.GenerateRedemptionCodes) ([]domain.RedemptionCode, error) {
	if input.DurationDays < 1 || input.DurationDays > 365 || input.Count < 1 || input.Count > 100 {
		return nil, ErrInvalidPackage
	}
	codes := make([]string, input.Count)
	for index := range codes {
		value, err := generateRedemptionCode()
		if err != nil {
			return nil, err
		}
		codes[index] = value
	}
	return s.repository.GenerateRedemptionCodes(adminID, input.DurationDays, input.Count, codes, time.Now())
}

func (s *Service) ListRedemptionCodes(adminID string, filter domain.RedemptionCodeFilter) (domain.RedemptionCodePage, error) {
	return s.repository.ListRedemptionCodes(adminID, filter)
}

func (s *Service) RevealRedemptionCodes(adminID string, ids []string) ([]domain.RedemptionCode, error) {
	if len(ids) < 1 || len(ids) > 100 {
		return nil, ErrInvalidPackage
	}
	return s.repository.RevealRedemptionCodes(adminID, ids)
}

func (s *Service) RedemptionCodeMessage(adminID, id string) (string, error) {
	if strings.TrimSpace(id) == "" {
		return "", ErrCodeNotFound
	}
	return s.repository.RedemptionCodeMessage(adminID, id)
}

func (s *Service) RevokeRedemptionCode(adminID, id string) error {
	if strings.TrimSpace(id) == "" {
		return ErrCodeNotFound
	}
	return s.repository.RevokeRedemptionCode(adminID, id, time.Now())
}

func (s *Service) RedeemCode(ownerID, text string) (domain.RedemptionResult, error) {
	if len([]rune(text)) > 4096 {
		return domain.RedemptionResult{}, ErrRedemptionTooLong
	}
	codes := ExtractRedemptionCodes(text)
	if len(codes) == 0 {
		return domain.RedemptionResult{}, ErrCodeRequired
	}
	if len(codes) > 1 {
		return domain.RedemptionResult{}, ErrMultipleCodes
	}
	return s.repository.RedeemCode(ownerID, codes[0], time.Now())
}

const redemptionAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

var redemptionPattern = regexp.MustCompile(`(?i)SPK\s*-\s*([A-HJ-KM-NP-Z2-9]{4})\s*-\s*([A-HJ-KM-NP-Z2-9]{4})\s*-\s*([A-HJ-KM-NP-Z2-9]{4})\s*-\s*([A-HJ-KM-NP-Z2-9]{4})`)

func ExtractRedemptionCodes(text string) []string {
	for _, dash := range []string{"‐", "‑", "‒", "–", "—", "―", "−", "－"} {
		text = strings.ReplaceAll(text, dash, "-")
	}
	seen := map[string]bool{}
	result := []string{}
	for _, match := range redemptionPattern.FindAllStringSubmatchIndex(text, -1) {
		if (match[0] > 0 && asciiAlphaNumeric(text[match[0]-1])) || (match[1] < len(text) && asciiAlphaNumeric(text[match[1]])) {
			continue
		}
		code := "SPK-" + strings.ToUpper(text[match[2]:match[3]]) + "-" + strings.ToUpper(text[match[4]:match[5]]) + "-" + strings.ToUpper(text[match[6]:match[7]]) + "-" + strings.ToUpper(text[match[8]:match[9]])
		if !seen[code] {
			seen[code] = true
			result = append(result, code)
		}
	}
	return result
}

func asciiAlphaNumeric(value byte) bool {
	return value >= '0' && value <= '9' || value >= 'A' && value <= 'Z' || value >= 'a' && value <= 'z'
}

func RedemptionCodeHash(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

func RedemptionMessage(days int, code string) string {
	return fmt.Sprintf("这是一个%d天套餐卡密：%s。兑换步骤：进入“我的”，打开“我的套餐”，找到“兑换卡密”，粘贴后点击“立即兑换”。你可以只复制卡密，也可以将本条完整消息复制到兑换框，系统会自动识别卡密。", days, code)
}

func generateRedemptionCode() (string, error) {
	raw := make([]byte, 16)
	maximum := big.NewInt(int64(len(redemptionAlphabet)))
	for index := range raw {
		value, err := rand.Int(rand.Reader, maximum)
		if err != nil {
			return "", err
		}
		raw[index] = redemptionAlphabet[value.Int64()]
	}
	return "SPK-" + string(raw[0:4]) + "-" + string(raw[4:8]) + "-" + string(raw[8:12]) + "-" + string(raw[12:16]), nil
}

func validate(kind string, days *int, fixed *time.Time) error {
	switch kind {
	case "duration":
		if days == nil || (*days != 7 && *days != 30 && *days != 90) || fixed != nil {
			return ErrInvalidPackage
		}
	case "fixed_date":
		if days != nil || fixed == nil || !fixed.After(time.Now()) {
			return ErrInvalidPackage
		}
	default:
		return ErrInvalidPackage
	}
	return nil
}
