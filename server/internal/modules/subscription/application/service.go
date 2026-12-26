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

type Service struct {
	repository Repository
	Center     *CardCenter
}

func New(repository Repository) *Service { return &Service{repository: repository} }

type PlanTierRepository interface {
	ListPlanTiers() ([]domain.PlanTierConfig, error)
	ListAdminPlanTiers(adminID string) ([]domain.PlanTierConfig, error)
	CreatePlanTier(adminID string, input domain.PlanTierCreate, now time.Time) (domain.PlanTierConfig, error)
	UpdatePlanTier(adminID, tierCode string, input domain.PlanTierUpdate, now time.Time) (domain.PlanTierConfig, error)
	DeletePlanTier(adminID, tierCode string, now time.Time) error
}

func (s *Service) ListPlanTiers() ([]domain.PlanTierConfig, error) {
	if repo, ok := s.repository.(PlanTierRepository); ok {
		return repo.ListPlanTiers()
	}
	return nil, ErrInvalidPackage
}

func (s *Service) ListAdminPlanTiers(adminID string) ([]domain.PlanTierConfig, error) {
	if repo, ok := s.repository.(PlanTierRepository); ok {
		return repo.ListAdminPlanTiers(adminID)
	}
	return nil, ErrInvalidPackage
}

func (s *Service) CreatePlanTier(adminID string, input domain.PlanTierCreate) (domain.PlanTierConfig, error) {
	repo, ok := s.repository.(PlanTierRepository)
	if !ok {
		return domain.PlanTierConfig{}, ErrInvalidPackage
	}
	return repo.CreatePlanTier(adminID, input, time.Now())
}

func (s *Service) UpdatePlanTier(adminID, tierCode string, input domain.PlanTierUpdate) (domain.PlanTierConfig, error) {
	repo, ok := s.repository.(PlanTierRepository)
	if !ok {
		return domain.PlanTierConfig{}, ErrInvalidPackage
	}
	return repo.UpdatePlanTier(adminID, tierCode, input, time.Now())
}

func (s *Service) DeletePlanTier(adminID, tierCode string) error {
	repo, ok := s.repository.(PlanTierRepository)
	if !ok {
		return ErrInvalidPackage
	}
	return repo.DeletePlanTier(adminID, tierCode, time.Now())
}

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

func (s *Service) ReserveDailyTargets(ownerID, douyinUID, runID string, requested int, at time.Time) (domain.Allowance, error) {
	return s.repository.ReserveDailyTargets(ownerID, douyinUID, runID, requested, at)
}

func (s *Service) BeginTargetSend(runID, conversationID string, at time.Time) error {
	return s.repository.BeginTargetSend(runID, conversationID, at)
}

func (s *Service) FinishTargetSend(runID, conversationID, outcome string, at time.Time) error {
	return s.repository.FinishTargetSend(runID, conversationID, outcome, at)
}

func (s *Service) DailyTargetUsage(ownerID, douyinUID string, at time.Time) (used, limit int, unlimited bool, err error) {
	return s.repository.DailyTargetUsage(ownerID, douyinUID, at)
}

func (s *Service) DailyDouyinTargetUsage(ownerID, douyinUID string, at time.Time) (int, error) {
	return s.repository.DailyDouyinTargetUsage(ownerID, douyinUID, at)
}

func (s *Service) ListQuotaLedger(ownerID string, limit, offset int) (domain.QuotaLedgerPage, error) {
	if limit < 1 || limit > 100 || offset < 0 {
		return domain.QuotaLedgerPage{}, ErrInvalidPackage
	}
	return s.repository.ListQuotaLedger(ownerID, limit, offset)
}

func (s *Service) ListAdminQuotaLedger(adminID string, filter domain.AdminQuotaLedgerFilter) (domain.QuotaLedgerPage, error) {
	filter.TargetAccount = strings.TrimSpace(filter.TargetAccount)
	if filter.Limit < 1 || filter.Limit > 100 || filter.Offset < 0 || len(filter.TargetAccount) > 100 ||
		(filter.GrantScope != "" && filter.GrantScope != "single" && filter.GrantScope != "bulk") {
		return domain.QuotaLedgerPage{}, ErrInvalidPackage
	}
	return s.repository.ListAdminQuotaLedger(adminID, filter)
}

func (s *Service) BulkQuotaGrantEstimate(adminID string) (int, error) {
	return s.repository.BulkQuotaGrantEstimate(adminID)
}

func (s *Service) BulkGrantPermanentQuota(adminID string, input domain.BulkQuotaGrant) (domain.BulkGrantResult, error) {
	input.RequestID, input.Note = strings.TrimSpace(input.RequestID), strings.TrimSpace(input.Note)
	if input.Amount < 1 || input.Amount > 1000000 || len(input.RequestID) > 100 || len([]rune(input.Note)) > 500 {
		return domain.BulkGrantResult{}, ErrInvalidPackage
	}
	return s.repository.BulkGrantPermanentQuota(adminID, input, time.Now())
}

func (s *Service) GrantPermanentQuota(adminID string, input domain.QuotaGrant) (domain.QuotaStatus, error) {
	input.TargetAccount, input.Note = strings.TrimSpace(input.TargetAccount), strings.TrimSpace(input.Note)
	if input.TargetAccount == "" || input.Amount < 1 || input.Amount > 1000000 || len([]rune(input.Note)) > 500 {
		return domain.QuotaStatus{}, ErrInvalidPackage
	}
	return s.repository.GrantPermanentQuota(adminID, input, time.Now())
}

func (s *Service) QuotaSettings(adminID string) ([]domain.DailyQuotaSetting, error) {
	return s.repository.QuotaSettings(adminID)
}
func (s *Service) ScheduleDailyQuota(adminID string, limit int, effectiveMode string) (domain.DailyQuotaSetting, error) {
	if effectiveMode == "" {
		effectiveMode = "next_day"
	}
	if limit < 0 || limit > 100000 || (effectiveMode != "next_day" && effectiveMode != "immediate") {
		return domain.DailyQuotaSetting{}, ErrInvalidPackage
	}
	return s.repository.ScheduleDailyQuota(adminID, limit, effectiveMode, time.Now())
}
func (s *Service) BulkGrantEstimate(adminID string) (int, error) {
	return s.repository.BulkGrantEstimate(adminID)
}
func (s *Service) BulkGrant(adminID string, input domain.BulkGrant) (domain.BulkGrantResult, error) {
	input.RequestID = strings.TrimSpace(input.RequestID)
	if validate(input.ValidityType, input.DurationDays, input.FixedExpiresAt) != nil || len(input.RequestID) > 100 {
		return domain.BulkGrantResult{}, ErrInvalidPackage
	}
	return s.repository.BulkGrant(adminID, input, time.Now())
}
func (s *Service) GrantLongTerm(adminID, targetAccount, note string) (domain.LongTermAuthorization, error) {
	targetAccount, note = strings.TrimSpace(targetAccount), strings.TrimSpace(note)
	if targetAccount == "" || len([]rune(note)) > 500 {
		return domain.LongTermAuthorization{}, ErrInvalidPackage
	}
	return s.repository.GrantLongTerm(adminID, targetAccount, note, time.Now())
}
func (s *Service) RevokeLongTerm(adminID, targetAccount, reason string) error {
	targetAccount, reason = strings.TrimSpace(targetAccount), strings.TrimSpace(reason)
	if targetAccount == "" || len([]rune(reason)) > 500 {
		return ErrInvalidPackage
	}
	return s.repository.RevokeLongTerm(adminID, targetAccount, reason, time.Now())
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
var quotaCodePattern = regexp.MustCompile(`(?i)SPQ\s*-\s*([A-HJ-KM-NP-Z2-9]{4})\s*-\s*([A-HJ-KM-NP-Z2-9]{4})\s*-\s*([A-HJ-KM-NP-Z2-9]{4})\s*-\s*([A-HJ-KM-NP-Z2-9]{4})`)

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
	return generateCode("SPK")
}
func generateCode(prefix string) (string, error) {
	raw := make([]byte, 16)
	maximum := big.NewInt(int64(len(redemptionAlphabet)))
	for index := range raw {
		value, err := rand.Int(rand.Reader, maximum)
		if err != nil {
			return "", err
		}
		raw[index] = redemptionAlphabet[value.Int64()]
	}
	return prefix + "-" + string(raw[0:4]) + "-" + string(raw[4:8]) + "-" + string(raw[8:12]) + "-" + string(raw[12:16]), nil
}

func extractCodes(text string, pattern *regexp.Regexp, prefix string) []string {
	for _, dash := range []string{"‐", "‑", "‒", "–", "—", "―", "−", "－"} {
		text = strings.ReplaceAll(text, dash, "-")
	}
	seen := map[string]bool{}
	out := []string{}
	for _, m := range pattern.FindAllStringSubmatchIndex(text, -1) {
		if (m[0] > 0 && asciiAlphaNumeric(text[m[0]-1])) || (m[1] < len(text) && asciiAlphaNumeric(text[m[1]])) {
			continue
		}
		code := prefix + "-" + strings.ToUpper(text[m[2]:m[3]]) + "-" + strings.ToUpper(text[m[4]:m[5]]) + "-" + strings.ToUpper(text[m[6]:m[7]]) + "-" + strings.ToUpper(text[m[8]:m[9]])
		if !seen[code] {
			seen[code] = true
			out = append(out, code)
		}
	}
	return out
}

func (s *Service) GenerateQuotaCodes(adminID string, amount, count int) ([]domain.QuotaRedemptionCode, error) {
	if amount < 1 || amount > 1000000 || count < 1 || count > 100 {
		return nil, ErrInvalidPackage
	}
	codes := make([]string, count)
	for i := range codes {
		v, err := generateCode("SPQ")
		if err != nil {
			return nil, err
		}
		codes[i] = v
	}
	return s.repository.GenerateQuotaCodes(adminID, amount, count, codes, time.Now())
}
func (s *Service) ListQuotaCodes(adminID string, filter domain.QuotaCodeFilter) (domain.QuotaCodePage, error) {
	if filter.Limit < 1 || filter.Limit > 100 || filter.Offset < 0 {
		return domain.QuotaCodePage{}, ErrInvalidPackage
	}
	return s.repository.ListQuotaCodes(adminID, filter)
}
func (s *Service) RevealQuotaCodes(adminID string, ids []string) ([]domain.QuotaRedemptionCode, error) {
	if len(ids) < 1 || len(ids) > 100 {
		return nil, ErrInvalidPackage
	}
	return s.repository.RevealQuotaCodes(adminID, ids)
}
func (s *Service) QuotaCodeMessage(adminID, id string) (string, error) {
	return s.repository.QuotaCodeMessage(adminID, strings.TrimSpace(id))
}
func (s *Service) RevokeQuotaCode(adminID, id string) error {
	return s.repository.RevokeQuotaCode(adminID, strings.TrimSpace(id), time.Now())
}
func (s *Service) RedeemQuotaCode(ownerID, text string) (domain.QuotaRedemptionResult, error) {
	if len([]rune(text)) > 4096 {
		return domain.QuotaRedemptionResult{}, ErrRedemptionTooLong
	}
	codes := extractCodes(text, quotaCodePattern, "SPQ")
	if len(codes) == 0 {
		return domain.QuotaRedemptionResult{}, ErrCodeRequired
	}
	if len(codes) > 1 {
		return domain.QuotaRedemptionResult{}, ErrMultipleCodes
	}
	return s.repository.RedeemQuotaCode(ownerID, codes[0], time.Now())
}

func (s *Service) ListLongTerm(adminID string, filter domain.LongTermAuthorizationFilter) (domain.LongTermAuthorizationPage, error) {
	if filter.Limit < 1 || filter.Limit > 100 || filter.Offset < 0 {
		return domain.LongTermAuthorizationPage{}, ErrInvalidPackage
	}
	switch filter.State {
	case "", "active", "revoked", "superseded":
	default:
		return domain.LongTermAuthorizationPage{}, ErrInvalidPackage
	}
	return s.repository.ListLongTerm(adminID, filter)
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
