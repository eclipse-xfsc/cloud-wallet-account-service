package keys

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/eclipse-xfsc/cloud-wallet-account-service/internal/profile"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// EnsureHumanProfile provisions a stable holder profile after the first presentation key exists.
// The generated DID must refer to an actually provisioned DID, not a synthetic identifier.
func (m Manager) EnsureHumanProfile(ctx context.Context, tenant, account string) error {
	cfg, err := profile.Load()
	if err != nil {
		return err
	}
	if tenant != cfg.TenantID {
		return fmt.Errorf("holder profile tenant mismatch")
	}
	base := strings.TrimRight(cfg.ServiceURL, "/")
	var key string
	if err := m.DB.QueryRowContext(ctx, `SELECT key_name FROM wallet_account.account_keys WHERE tenant_id=$1 AND account_id=$2 AND namespace=$1 AND purpose='holder-presentation' ORDER BY generation ASC LIMIT 1`, tenant, account).Scan(&key); err != nil {
		return err
	}
	desired, err := cfg.Resolve(tenant, account, key)
	if err != nil {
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
		if token := os.Getenv("HOLDER_PROFILE_ADMIN_TOKEN"); token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		return client.Do(req)
	}
	res, err := call(http.MethodGet, nil)
	if err != nil {
		return err
	}
	status := res.StatusCode
	var current profile.Payload
	if status == 200 {
		err = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&current)
	}
	res.Body.Close()
	if err != nil {
		return err
	}
	if status == 200 && current == desired {
		return nil
	}
	if status != 200 && status != 404 {
		return fmt.Errorf("holder profile lookup: HTTP %d", status)
	}
	body, err := json.Marshal(desired)
	if err != nil {
		return err
	}
	res, err = call(http.MethodPut, body)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 && res.StatusCode != 201 {
		return fmt.Errorf("holder profile provisioning: HTTP %d", res.StatusCode)
	}
	return nil
}
