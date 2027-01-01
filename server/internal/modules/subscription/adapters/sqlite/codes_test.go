package sqlite

import (
	"bytes"
	"errors"
	"sparkpilot/server/internal/modules/subscription/application"
	"sparkpilot/server/internal/modules/subscription/domain"
	"testing"
	"time"
)

func TestRedemptionCodeLifecycleAndStacking(t *testing.T) {
	repository := testRepository(t)
	repository.CodeKey = bytes.Repeat([]byte{7}, 32)
	now := time.Date(2026, 10, 8, 10, 0, 0, 0, time.UTC)
	code := "SPK-7K9M-H2QF-8T3R-ABCD"
	created, err := repository.GenerateRedemptionCodes("admin", domain.TierMember, 45, 1, []string{code}, now)
	if err != nil || len(created) != 1 || created[0].MaskedCode != "SPK-••••-••••-••••-ABCD" || created[0].Code != "" || created[0].TierCode != domain.TierMember || created[0].TierName != "会员" {
		t.Fatalf("created=%+v err=%v", created, err)
	}
	page, err := repository.ListRedemptionCodes("admin", domain.RedemptionCodeFilter{Limit: 50})
	if err != nil || page.Total != 1 || page.Codes[0].Code != "" || page.Codes[0].TierCode != domain.TierMember || page.Codes[0].TierName != "会员" {
		t.Fatalf("page=%+v err=%v", page, err)
	}
	revealed, err := repository.RevealRedemptionCodes("admin", []string{created[0].ID})
	if err != nil || len(revealed) != 1 || revealed[0].Code != code || revealed[0].TierCode != domain.TierMember {
		t.Fatalf("revealed=%+v err=%v", revealed, err)
	}
	message, err := repository.RedemptionCodeMessage("admin", created[0].ID)
	if err != nil || message != application.RedemptionMessageForTier("会员", 45, code) {
		t.Fatalf("message=%q err=%v", message, err)
	}
	first, err := repository.RedeemCode("user", code, now)
	if err != nil || first.AlreadyRedeemed || !first.Entitlement.ExpiresAt.Equal(now.AddDate(0, 0, 45)) {
		t.Fatalf("first=%+v err=%v", first, err)
	}
	again, err := repository.RedeemCode("user", code, now.Add(time.Minute))
	if err != nil || !again.AlreadyRedeemed || again.Entitlement.ID != first.Entitlement.ID {
		t.Fatalf("again=%+v err=%v", again, err)
	}
	if _, err = repository.DB.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash)
      VALUES('other','100002','user','s','h')`); err != nil {
		t.Fatal(err)
	}
	if _, err = repository.RedeemCode("other", code, now); !errors.Is(err, application.ErrCodeUsed) {
		t.Fatalf("other user error=%v", err)
	}
	secondCode := "SPK-WXYZ-2345-6789-QWER"
	second, err := repository.GenerateRedemptionCodes("admin", domain.TierMember, 365, 1, []string{secondCode}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err = repository.RevokeRedemptionCode("admin", second[0].ID, now); err != nil {
		t.Fatal(err)
	}
	if _, err = repository.RedeemCode("user", secondCode, now); !errors.Is(err, application.ErrCodeRevoked) {
		t.Fatalf("revoked error=%v", err)
	}
}

func TestRedemptionCodeCustomTier(t *testing.T) {
	repository := testRepository(t)
	repository.CodeKey = bytes.Repeat([]byte{9}, 32)
	now := time.Date(2026, 10, 8, 10, 0, 0, 0, time.UTC)

	studio, err := repository.CreatePlanTier("admin", domain.PlanTierCreate{
		DisplayName:        "超级会员",
		DailyTargetLimit:   100,
		DailyScheduledRuns: 3,
		MaxDouyinAccounts:  5,
		QueuePriority:      90,
	}, now)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = repository.GenerateRedemptionCodes("admin", "free", 30, 1, []string{"SPK-FREE-2345-6789-ABCD"}, now); !errors.Is(err, application.ErrInvalidPackage) {
		t.Fatalf("expected free tier rejected, got %v", err)
	}
	if _, err = repository.GenerateRedemptionCodes("admin", "missing_tier", 30, 1, []string{"SPK-MISS-2345-6789-ABCD"}, now); !errors.Is(err, application.ErrInvalidPackage) {
		t.Fatalf("expected missing tier rejected, got %v", err)
	}

	memberCode := "SPK-MEMB-2345-6789-AAAA"
	studioCode := "SPK-STUD-2345-6789-BBBB"
	if _, err = repository.GenerateRedemptionCodes("admin", domain.TierMember, 10, 1, []string{memberCode}, now); err != nil {
		t.Fatal(err)
	}
	created, err := repository.GenerateRedemptionCodes("admin", studio.TierCode, 30, 1, []string{studioCode}, now)
	if err != nil || len(created) != 1 || created[0].TierCode != studio.TierCode || created[0].TierName != "超级会员" {
		t.Fatalf("created=%+v err=%v", created, err)
	}
	filtered, err := repository.ListRedemptionCodes("admin", domain.RedemptionCodeFilter{TierCode: studio.TierCode, Limit: 50})
	if err != nil || filtered.Total != 1 || filtered.Codes[0].TierCode != studio.TierCode || filtered.Codes[0].TierName != "超级会员" {
		t.Fatalf("filtered=%+v err=%v", filtered, err)
	}
	msg, err := repository.RedemptionCodeMessage("admin", created[0].ID)
	if err != nil || msg != application.RedemptionMessageForTier("超级会员", 30, studioCode) {
		t.Fatalf("msg=%q err=%v", msg, err)
	}
	redeemed, err := repository.RedeemCode("user", studioCode, now)
	if err != nil || redeemed.Entitlement.TierCode != studio.TierCode || !redeemed.Entitlement.ExpiresAt.Equal(now.AddDate(0, 0, 30)) {
		t.Fatalf("redeemed=%+v err=%v", redeemed, err)
	}
}
