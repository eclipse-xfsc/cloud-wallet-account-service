package keys

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// EnsureHumanProfile provisions a stable holder profile after the first signing key exists.
// The DID template must refer to an actually provisioned DID, not a synthetic identifier.
func (m Manager) EnsureHumanProfile(ctx context.Context, tenant, account string) error {
	base := strings.TrimRight(os.Getenv("HOLDER_PROFILE_API_URL"), "/")
	if base == "" {
		return nil
	}
	expand := func(s string) string { return strings.NewReplacer("{tenant}", tenant, "{account}", account).Replace(s) }
	did := expand(os.Getenv("HOLDER_PROFILE_DID_TEMPLATE"))
	origin := expand(os.Getenv("HOLDER_PROFILE_ORIGIN_TEMPLATE"))
	if !strings.HasPrefix(did, "did:") || !strings.HasPrefix(origin, "https://") {
		return fmt.Errorf("holder DID and HTTPS origin templates required")
	}
	var key string
	if err := m.DB.QueryRowContext(ctx, `SELECT key_name FROM wallet_account.account_keys WHERE tenant_id=$1 AND account_id=$2 AND namespace=$1 AND purpose='holder-signing' ORDER BY generation ASC LIMIT 1`, tenant, account).Scan(&key); err != nil {
		return err
	}
	endpoint := base + "/v1/tenants/" + url.PathEscape(tenant) + "/internal/presentation-profiles/holder/human"
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	call := func(method string, body []byte) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("X-GroupId", account)
		req.Header.Set("X-TenantId", tenant)
		req.Header.Set("Content-Type", "application/json")
		return client.Do(req)
	}
	res, err := call(http.MethodGet, nil)
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode == 200 {
		return nil
	}
	if res.StatusCode != 404 {
		return fmt.Errorf("holder profile lookup: HTTP %d", res.StatusCode)
	}
	body, err := json.Marshal(map[string]interface{}{"enabled": true, "did": did, "origin": origin, "keyNamespace": tenant, "keyGroup": account, "keyId": key, "signingAlgorithm": "ES256"})
	if err != nil {
		return err
	}
	res, err = call(http.MethodPut, body)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("holder profile provisioning: HTTP %d", res.StatusCode)
	}
	return nil
}
