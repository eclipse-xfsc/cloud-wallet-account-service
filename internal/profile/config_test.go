package profile

import "testing"

func TestResolve(t *testing.T) {
	c := Config{TenantID: "demo-tenant", Domain: "example.org", RequestObjectPolicyURL: "http://policy/accept"}
	p, e := c.Resolve("demo-tenant", "account", "holder-presentation-2")
	if e != nil || !p.Enabled || p.DID != "did:web:demo-tenant.example.org" || p.Origin != "https://demo-tenant.example.org" || p.KeyNamespace != "demo-tenant" || p.KeyGroup != "account" || p.KeyID != "holder-presentation-2" || p.SigningAlgorithm != "ES256" || p.RequestObjectPolicyURL != c.RequestObjectPolicyURL {
		t.Fatalf("unexpected profile: %+v %v", p, e)
	}
	if _, e = c.Resolve("other", "account", "key"); e == nil {
		t.Fatal("accepted foreign tenant")
	}
}
func TestLoad(t *testing.T) {
	t.Setenv("HOLDER_PROFILE_CONFIG", `{"serviceUrl":"http://verification:8080","domain":"example.org","tenantId":"demo-tenant"}`)
	if _, e := Load(); e != nil {
		t.Fatal(e)
	}
	t.Setenv("HOLDER_PROFILE_CONFIG", `{"serviceUrl":"http://verification:8080"}`)
	if _, e := Load(); e == nil {
		t.Fatal("accepted missing global values")
	}
}
