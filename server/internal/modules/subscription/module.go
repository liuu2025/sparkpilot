package subscription

import (
	"database/sql"
	"fmt"
	"net/http"
	"sparkpilot/server/internal/modules/subscription/adapters/httpapi"
	cardhub "sparkpilot/server/internal/modules/subscription/adapters/hub"
	subscriptionsqlite "sparkpilot/server/internal/modules/subscription/adapters/sqlite"
	"sparkpilot/server/internal/modules/subscription/application"
)

type HubConfig struct{ BaseURL, AppID, Key, QuotaEntitlement, QuotaUnit string }

func Register(mux *http.ServeMux, db *sql.DB, owner func(*http.Request) (string, bool), encodedCodeKey string, configs ...HubConfig) (*application.Service, error) {
	key, err := subscriptionsqlite.ParseCodeKey(encodedCodeKey)
	if err != nil {
		return nil, err
	}
	service := application.New(subscriptionsqlite.Repository{DB: db, CodeKey: key})
	if len(configs) > 0 {
		c := configs[0]
		if (c.BaseURL != "" || c.AppID != "" || c.Key != "") && (c.BaseURL == "" || c.AppID == "" || c.Key == "" || c.QuotaEntitlement == "" || c.QuotaUnit == "") {
			return nil, fmt.Errorf("incomplete card center configuration")
		}
		if c.BaseURL != "" && c.AppID != "" && c.Key != "" && c.QuotaEntitlement != "" && c.QuotaUnit != "" {
			if len(key) != 32 {
				return nil, fmt.Errorf("card center requires card encryption key")
			}
			service.Center = &application.CardCenter{Hub: cardhub.Client{BaseURL: c.BaseURL, AppID: c.AppID, Key: c.Key, QuotaEntitlement: c.QuotaEntitlement, QuotaUnit: c.QuotaUnit}, Store: subscriptionsqlite.Repository{DB: db, CodeKey: key}, AppID: c.AppID, QuotaEntitlement: c.QuotaEntitlement, QuotaUnit: c.QuotaUnit}
		}
	}
	httpapi.NewHandler(service, owner).Register(mux)
	return service, nil
}
