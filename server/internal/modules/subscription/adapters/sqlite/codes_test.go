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
	created, err := repository.GenerateRedemptionCodes("admin", 45, 1, []string{code}, now)
	if err != nil || len(created) != 1 || created[0].MaskedCode != "SPK-••••-••••-••••-ABCD" || created[0].Code != "" {
		t.Fatalf("created=%+v err=%v", created, err)
	}
	page, err := repository.ListRedemptionCodes("admin", domain.RedemptionCodeFilter{Limit: 50})
	if err != nil || page.Total != 1 || page.Codes[0].Code != "" {
		t.Fatalf("page=%+v err=%v", page, err)
	}
	revealed, err := repository.RevealRedemptionCodes("admin", []string{created[0].ID})
	if err != nil || len(revealed) != 1 || revealed[0].Code != code {
		t.Fatalf("revealed=%+v err=%v", revealed, err)
	}
	message, err := repository.RedemptionCodeMessage("admin", created[0].ID)
	if err != nil || message != application.RedemptionMessage(45, code) {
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
	second, err := repository.GenerateRedemptionCodes("admin", 365, 1, []string{secondCode}, now)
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
