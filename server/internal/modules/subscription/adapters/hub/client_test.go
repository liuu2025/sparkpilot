package hub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCardClientDeclaresActualV2LimitsAndKeepsResultSchemaIndependent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.RawQuery != "" || r.Header.Get("X-App-ID") != "app" || r.Header.Get("X-App-Key") != "private" {
			t.Error("wrong authentication")
		}
		var in struct {
			SchemaVersion int              `json:"schema_version"`
			Limits        []map[string]any `json:"capability_limits"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			t.Error(err)
		}
		if in.SchemaVersion != 2 || len(in.Limits) != 2 || in.Limits[0]["max_duration_days"] != float64(365) || in.Limits[1]["supports_expiring_quota"] != false || in.Limits[1]["max_quota_amount"] != float64(1000000) {
			t.Errorf("incorrect declared limits: %+v", in)
		}
		_, _ = w.Write([]byte(`{"code":0,"data":{"schema_version":1,"card_id":"card","status":"unused","supported":true,"parameter_check":{"version":2,"supported":true,"reasons":[]}}}`))
	}))
	defer server.Close()
	c := Client{BaseURL: server.URL, AppID: "app", Key: "private", QuotaEntitlement: "quota_test", QuotaUnit: "次"}
	p, err := c.Preview("card")
	if err != nil || p.SchemaVersion != 1 || p.ParameterCheck.Version != 2 {
		t.Fatalf("preview=%+v err=%v", p, err)
	}
}
