package profile

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
)

type Payload struct {
	Enabled                      bool   `json:"enabled"`
	DID                          string `json:"did"`
	Origin                       string `json:"origin"`
	KeyNamespace                 string `json:"keyNamespace"`
	KeyGroup                     string `json:"keyGroup"`
	KeyID                        string `json:"keyId"`
	SigningAlgorithm             string `json:"signingAlgorithm"`
	RequestObjectPolicyURL       string `json:"requestObjectPolicyUrl"`
	CredentialSelectionPolicyURL string `json:"credentialSelectionPolicyUrl"`
}
type Config struct {
	ServiceURL                   string `json:"serviceUrl"`
	Domain                       string `json:"domain"`
	TenantID                     string `json:"tenantId"`
	RequestObjectPolicyURL       string `json:"requestObjectPolicyUrl"`
	CredentialSelectionPolicyURL string `json:"credentialSelectionPolicyUrl"`
}

func Load() (Config, error) {
	var c Config
	if err := json.Unmarshal([]byte(os.Getenv("HOLDER_PROFILE_CONFIG")), &c); err != nil {
		return c, fmt.Errorf("invalid HOLDER_PROFILE_CONFIG: %w", err)
	}
	u, e := url.Parse(c.ServiceURL)
	if e != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return c, fmt.Errorf("invalid holder profile serviceUrl")
	}
	if !validDNS(c.Domain) || !validDNS(c.TenantID) || strings.Contains(c.TenantID, ".") {
		return c, fmt.Errorf("invalid global.domain or global.tenantId")
	}
	return c, nil
}

func validDNS(s string) bool {
	if len(s) > 253 {
		return false
	}
	for _, label := range strings.Split(s, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return false
			}
		}
	}
	return true
}

func (c Config) Resolve(tenant, account, key string) (Payload, error) {
	if tenant != c.TenantID || account == "" || key == "" || !validDNS(c.Domain) || !validDNS(tenant) || strings.Contains(tenant, ".") || !validDNS(tenant+"."+c.Domain) {
		return Payload{}, fmt.Errorf("invalid holder identity or tenant mismatch")
	}
	host := tenant + "." + c.Domain
	return Payload{Enabled: true, DID: "did:web:" + host, Origin: "https://" + host, KeyNamespace: tenant, KeyGroup: account, KeyID: key, SigningAlgorithm: "ES256", RequestObjectPolicyURL: c.RequestObjectPolicyURL, CredentialSelectionPolicyURL: c.CredentialSelectionPolicyURL}, nil
}
