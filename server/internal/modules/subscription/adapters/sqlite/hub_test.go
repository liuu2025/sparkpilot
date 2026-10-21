package sqlite

import (
	"errors"
	cardhub "sparkpilot/server/internal/modules/subscription/adapters/hub"
	"sparkpilot/server/internal/modules/subscription/application"
	"sparkpilot/server/internal/modules/subscription/domain"
	"sparkpilot/server/internal/platform/database"
	"sync"
	"testing"
	"time"
)

type centerStub struct {
	redeemEntered chan struct{}
	allowRedeem   chan struct{}
	mu            sync.Mutex
	snapshot      domain.HubSnapshot
	results       map[string]domain.HubResult
	redeemCalls   int
	loseResponse  bool
	mismatch      bool
	expiring      bool
	at            int64
}

func newCenterStub(kind string) *centerStub {
	rule := domain.HubRule{Entitlement: "quota_test", Type: "quota", RuleVersion: 1, Unit: "次", Amount: 100}
	if kind == "duration" {
		rule = domain.HubRule{Entitlement: "member", Type: "duration", RuleVersion: 1, Days: 30}
	}
	return &centerStub{snapshot: domain.HubSnapshot{SchemaVersion: 1, PlanID: "plan", PlanVersion: 1, Name: "套餐", Rule: rule}, results: map[string]domain.HubResult{}, at: time.Now().Add(-time.Hour).Unix()}
}
func (f *centerStub) Preview(string) (domain.HubPreview, error) {
	p := domain.HubPreview{SchemaVersion: 1, CardID: "card", Status: "unused", Snapshot: f.snapshot, Supported: true}
	p.ParameterCheck.Version = 2
	p.ParameterCheck.Reasons = []string{}
	p.ParameterCheck.Supported = !f.expiring
	if f.expiring {
		p.Snapshot.Rule.ValidDays = 7
	}
	return p, nil
}
func (f *centerStub) Redeem(r domain.HubRedemption) (domain.HubResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.redeemCalls++
	if f.redeemEntered != nil {
		close(f.redeemEntered)
		<-f.allowRedeem
	}
	out := domain.HubResult{SchemaVersion: 1, ID: "red-" + r.RequestID, AppID: r.AppID, CardID: "card", RequestID: r.RequestID, UserID: r.UserID, Snapshot: f.snapshot, RedeemedAt: f.at}
	if f.mismatch {
		out.UserID = "another-user"
	}
	f.results[r.RequestID] = out
	if f.loseResponse {
		return domain.HubResult{}, errors.New("response lost")
	}
	return out, nil
}
func (f *centerStub) Result(r domain.HubRedemption) (domain.HubResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out, ok := f.results[r.RequestID]
	if !ok {
		return out, &cardhub.Error{Status: 404, Code: "result_not_found"}
	}
	return out, nil
}
func centerFor(r Repository, f *centerStub) *application.CardCenter {
	return &application.CardCenter{Hub: f, Store: r, AppID: "app", QuotaEntitlement: "quota_test", QuotaUnit: "次"}
}
func retryHub(t *testing.T, r Repository, id string) {
	t.Helper()
	if _, err := r.DB.Exec(`UPDATE hub_card_redemptions SET retry_at=0,lease_until=0 WHERE request_id=?`, id); err != nil {
		t.Fatal(err)
	}
}

func TestHubLostResponseRestartsAndCreditsOnce(t *testing.T) {
	r := testRepository(t)
	r.CodeKey = make([]byte, 32)
	f := newCenterStub("quota")
	f.loseResponse = true
	c := centerFor(r, f)
	first, err := c.Start("user", "HUB-abcd-1234")
	if err != nil || first.State != "submitting" {
		t.Fatalf("first=%+v err=%v", first, err)
	}
	var ciphertext string
	if err = r.DB.QueryRow(`SELECT code_ciphertext FROM hub_card_redemptions`).Scan(&ciphertext); err != nil || ciphertext == first.Code {
		t.Fatal("card was not encrypted")
	}
	retryHub(t, r, first.RequestID)
	restarted := centerFor(r, f)
	restarted.Process(first)
	got, err := restarted.Start("user", "hub abcd 1234")
	if err != nil || got.State != "credited" {
		t.Fatalf("recovery=%+v err=%v", got, err)
	}
	var balance, count int
	_ = r.DB.QueryRow(`SELECT balance FROM permanent_quota_wallets WHERE owner_user_id='user'`).Scan(&balance)
	_ = r.DB.QueryRow(`SELECT COUNT(*) FROM permanent_quota_ledger WHERE change_type='code_redemption'`).Scan(&count)
	if balance != 100 || count != 1 || f.redeemCalls != 1 {
		t.Fatalf("balance=%d ledger=%d remote calls=%d", balance, count, f.redeemCalls)
	}
	if _, err = restarted.Start("admin", "HUBabcd1234"); !errors.Is(err, application.ErrCodeUsed) {
		t.Fatalf("other user err=%v", err)
	}
}
func TestHubCreditFailureRollsBackAndRecovers(t *testing.T) {
	r := testRepository(t)
	r.CodeKey = make([]byte, 32)
	f := newCenterStub("quota")
	c := centerFor(r, f)
	if _, err := r.DB.Exec(`CREATE TRIGGER fail_credit BEFORE INSERT ON permanent_quota_ledger BEGIN SELECT RAISE(ABORT,'injected failure'); END`); err != nil {
		t.Fatal(err)
	}
	first, err := c.Start("user", "hub-credit-failure")
	if err != nil || first.State != "confirmed" {
		t.Fatalf("first=%+v err=%v", first, err)
	}
	var count int
	_ = r.DB.QueryRow(`SELECT COUNT(*) FROM permanent_quota_wallets`).Scan(&count)
	if count != 0 {
		t.Fatal("wallet credit escaped transaction")
	}
	_, _ = r.DB.Exec(`DROP TRIGGER fail_credit`)
	retryHub(t, r, first.RequestID)
	c.Process(first)
	got, _ := r.GetHub("user", "app", first.RequestID)
	if got.State != "credited" || f.redeemCalls != 1 {
		t.Fatalf("recovery=%+v calls=%d", got, f.redeemCalls)
	}
}
func TestHubDurationBlocksOtherSourcesUntilOriginalTimeRecovered(t *testing.T) {
	r := testRepository(t)
	r.CodeKey = make([]byte, 32)
	f := newCenterStub("duration")
	f.loseResponse = true
	f.at = time.Now().Add(-48 * time.Hour).Unix()
	c := centerFor(r, f)
	first, err := c.Start("user", "hub-duration")
	if err != nil {
		t.Fatal(err)
	}
	days := 7
	if _, err = r.Grant("admin", domain.DirectGrant{TargetAccount: "100001", ValidityType: "duration", DurationDays: &days}, time.Now()); !errors.Is(err, application.ErrHubPending) {
		t.Fatalf("admin grant crossed pending hub: %v", err)
	}
	if _, err = c.Start("user", "hub-second"); !errors.Is(err, application.ErrHubPending) {
		t.Fatalf("second redemption err=%v", err)
	}
	retryHub(t, r, first.RequestID)
	c.Process(first)
	var start, end int64
	if err = r.DB.QueryRow(`SELECT starts_at,expires_at FROM package_entitlements WHERE owner_user_id='user'`).Scan(&start, &end); err != nil {
		t.Fatal(err)
	}
	if start != f.at*1000 || end != (f.at+30*86400)*1000 {
		t.Fatalf("original time lost: %d %d", start, end)
	}
	next, err := r.Grant("admin", domain.DirectGrant{TargetAccount: "100001", ValidityType: "duration", DurationDays: &days}, time.Now())
	if err != nil || next.StartsAt.UnixMilli() != end {
		t.Fatalf("local grant=%+v err=%v", next, err)
	}
	// Local administrators still generate and redeem both card types.
	_, err = r.GenerateRedemptionCodes("admin", 7, 1, []string{"SPK-ABCD-EFGH-JKMN-PQRS"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.RedeemCode("user", "SPK-ABCD-EFGH-JKMN-PQRS", time.Now()); err != nil {
		t.Fatal(err)
	}
	_, err = r.GenerateQuotaCodes("admin", 50, 1, []string{"SPQ-ABCD-EFGH-JKMN-PQRS"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.RedeemQuotaCode("user", "SPQ-ABCD-EFGH-JKMN-PQRS", time.Now()); err != nil {
		t.Fatal(err)
	}
}
func TestHubRejectsUnsupportedQuotaAndQuarantinesMismatchedResult(t *testing.T) {
	for _, mode := range []string{"expiring", "wrong-user"} {
		t.Run(mode, func(t *testing.T) {
			r := testRepository(t)
			r.CodeKey = make([]byte, 32)
			f := newCenterStub("quota")
			f.expiring = mode == "expiring"
			f.mismatch = mode == "wrong-user"
			got, err := centerFor(r, f).Start("user", "hub-test")
			if err != nil {
				t.Fatal(err)
			}
			expected := "review"
			if f.expiring {
				expected = "rejected"
				if f.redeemCalls != 0 {
					t.Fatal("unsupported card consumed")
				}
			}
			if got.State != expected {
				t.Fatalf("state=%s", got.State)
			}
			var count int
			_ = r.DB.QueryRow(`SELECT COUNT(*) FROM permanent_quota_wallets`).Scan(&count)
			if count != 0 {
				t.Fatal("invalid result credited")
			}
		})
	}
}
func TestHubDoesNotCreditNewRegistrationLifecycle(t *testing.T) {
	r := testRepository(t)
	r.CodeKey = make([]byte, 32)
	f := newCenterStub("quota")
	f.loseResponse = true
	c := centerFor(r, f)
	first, err := c.Start("user", "hub-old-lifecycle")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = r.DB.Exec(`UPDATE platform_users SET account_lifecycle_no=2 WHERE id='user'`)
	retryHub(t, r, first.RequestID)
	c.Process(first)
	got, _ := r.GetHub("user", "app", first.RequestID)
	if got.State != "review" || got.ErrorCode != "owner_lifecycle_ended" {
		t.Fatalf("state=%+v", got)
	}
	records, err := c.List("user")
	if err != nil || len(records) != 0 {
		t.Fatalf("old lifecycle visible: %+v %v", records, err)
	}
}
func TestHubTwoInstancesShareOneRequestWithoutHoldingDatabaseAcrossNetwork(t *testing.T) {
	r := testRepository(t)
	r.CodeKey = make([]byte, 32)
	var seq int
	var name, path string
	if err := r.DB.QueryRow(`PRAGMA database_list`).Scan(&seq, &name, &path); err != nil {
		t.Fatal(err)
	}
	db2, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db2.Close()
	other := Repository{DB: db2, CodeKey: r.CodeKey}
	f := newCenterStub("quota")
	f.redeemEntered = make(chan struct{})
	f.allowRedeem = make(chan struct{})
	done := make(chan error, 1)
	go func() { _, e := centerFor(r, f).Start("user", "hub-concurrent"); done <- e }()
	select {
	case <-f.redeemEntered:
	case <-time.After(10 * time.Second):
		t.Fatal("remote call not entered")
	}
	second, err := centerFor(other, f).Start("user", "hub-concurrent")
	if err != nil || second.State != "submitting" {
		close(f.allowRedeem)
		t.Fatalf("second=%+v err=%v", second, err)
	}
	close(f.allowRedeem)
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	final, err := centerFor(other, f).Start("user", "hub-concurrent")
	if err != nil || final.State != "credited" || f.redeemCalls != 1 {
		t.Fatalf("final=%+v calls=%d err=%v", final, f.redeemCalls, err)
	}
}
func TestRejectedPreviewDoesNotReserveAnotherUsersCard(t *testing.T) {
	r := testRepository(t)
	r.CodeKey = make([]byte, 32)
	f := newCenterStub("quota")
	f.expiring = true
	first, err := centerFor(r, f).Start("user", "hub-rejected")
	if err != nil || first.State != "rejected" {
		t.Fatalf("first=%+v err=%v", first, err)
	}
	f.expiring = false
	second, err := centerFor(r, f).Start("admin", "hub-rejected")
	if err != nil || second.State != "credited" {
		t.Fatalf("second=%+v err=%v", second, err)
	}
}
