package runtimes

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

type fakeTokens struct {
	spaces []string
	err    error
}

func (f *fakeTokens) SpaceToken(_ context.Context, spaceID string) (string, error) {
	f.spaces = append(f.spaces, spaceID)
	return "token-of-" + spaceID, f.err
}

func restrictedDeployer(t *testing.T, tokens SpaceTokens) (*Deployer, *[]recorded) {
	kube, requests := fakeKube(t, http.StatusOK)
	network, err := ParseSandboxNetwork("gruent-system:4222", "")
	if err != nil {
		t.Fatal(err)
	}
	return &Deployer{Kube: kube, Config: Config{
		Namespace: "gruent-runtime",
		Vault:     Vault{Address: "http://vault:8200", Username: "runtime", Password: "vault-password"},
		Sandbox:   Sandbox{Tokens: tokens, Network: network},
	}}, requests
}

func objectNames(requests []recorded) []string {
	var names []string
	for _, request := range requests {
		path, _, _ := strings.Cut(request.Path, "?")
		names = append(names, path[strings.LastIndex(path, "/")+1:])
	}
	return names
}

func TestSandboxGetsItsOwnTokenAndNetworkPolicy(t *testing.T) {
	tokens := &fakeTokens{}
	deployer, requests := restrictedDeployer(t, tokens)
	if err := deployer.Deploy(context.Background(), Worker{Name: "deployment-d1", DeploymentID: "d1", Environment: "sandbox", SpaceID: "s1"}); err != nil {
		t.Fatal(err)
	}
	// The restrictions exist before the worker does.
	want := []string{StorageSecretName, SandboxNetworkPolicyName, "deployment-d1-vault", "deployment-d1"}
	if names := objectNames(*requests); !slices.Equal(names, want) {
		t.Fatalf("applied %v, want %v", names, want)
	}
	if !slices.Equal(tokens.spaces, []string{"s1"}) {
		t.Errorf("issued tokens for %v", tokens.spaces)
	}
	if data, _ := (*requests)[2].Body["stringData"].(map[string]any); data["VAULT_TOKEN"] != "token-of-s1" {
		t.Errorf("unexpected token secret %v", (*requests)[2].Body)
	}
	encoded, _ := json.Marshal((*requests)[3].Body)
	if want := `"secretKeyRef":{"key":"VAULT_TOKEN","name":"deployment-d1-vault"}`; !strings.Contains(string(encoded), want) {
		t.Errorf("deployment does not contain %s:\n%s", want, encoded)
	}
	for _, unwanted := range []string{"token-of-s1", VaultSecretName, "VAULT_USERNAME", "VAULT_PASSWORD"} {
		if strings.Contains(string(encoded), unwanted) {
			t.Errorf("deployment contains %s", unwanted)
		}
	}
}

func TestProductionIsNotRestricted(t *testing.T) {
	tokens := &fakeTokens{}
	deployer, requests := restrictedDeployer(t, tokens)
	if err := deployer.Deploy(context.Background(), Worker{Name: "deployment-d1", DeploymentID: "d1", Environment: "production", SpaceID: "s1"}); err != nil {
		t.Fatal(err)
	}
	if names := objectNames(*requests); !slices.Equal(names, []string{StorageSecretName, VaultSecretName, "deployment-d1"}) {
		t.Errorf("applied %v", names)
	}
	if len(tokens.spaces) != 0 {
		t.Errorf("issued tokens for %v", tokens.spaces)
	}
}

func TestSandboxIsNotDeployedWithoutItsToken(t *testing.T) {
	deployer, requests := restrictedDeployer(t, &fakeTokens{err: errors.New("vault is sealed")})
	err := deployer.Deploy(context.Background(), Worker{Name: "deployment-d1", DeploymentID: "d1", Environment: "sandbox", SpaceID: "s1"})
	if err == nil || !strings.Contains(err.Error(), "vault is sealed") {
		t.Errorf("unexpected error %v", err)
	}
	if slices.Contains(objectNames(*requests), "deployment-d1") {
		t.Error("the worker was deployed")
	}
}

func TestRemoveDeletesTheToken(t *testing.T) {
	kube, requests := fakeKube(t, http.StatusNotFound)
	deployer := &Deployer{Kube: kube, Config: Config{Namespace: "gruent-runtime"}}
	if err := deployer.Remove(context.Background(), "deployment-d1"); err != nil {
		t.Fatal(err)
	}
	if names := objectNames(*requests); !slices.Equal(names, []string{"deployment-d1", "deployment-d1-vault"}) {
		t.Errorf("deleted %v", names)
	}
}

func TestVaultSpaceTokens(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch {
		case r.URL.Path == "/v1/auth/userpass/login/controller" && body["password"] == "pw":
			_, _ = w.Write([]byte(`{"auth":{"client_token":"login"}}`))
		case r.URL.Path == "/v1/auth/token/create/runtime-sandbox" && r.Header.Get("X-Vault-Token") == "login" && body["entity_alias"] == "s1":
			_, _ = w.Write([]byte(`{"auth":{"client_token":"space"}}`))
		default:
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"errors":["permission denied"]}`))
		}
	}))
	t.Cleanup(server.Close)

	tokens, err := NewVaultSpaceTokens(strings.TrimPrefix(server.URL, "http://"), "controller", "pw", "runtime-sandbox")
	if err != nil {
		t.Fatal(err)
	}
	if token, err := tokens.SpaceToken(context.Background(), "s1"); err != nil || token != "space" {
		t.Errorf("got %q, %v", token, err)
	}
	if _, err := tokens.SpaceToken(context.Background(), ""); err == nil {
		t.Error("issued a token without a space")
	}
	tokens.Password = "wrong"
	if _, err := tokens.SpaceToken(context.Background(), "s1"); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Errorf("unexpected error %v", err)
	}
	if _, err := NewVaultSpaceTokens("vault:8200", "", "", "runtime-sandbox"); err == nil {
		t.Error("accepted missing credentials")
	}
}

func TestSandboxNetworkPolicy(t *testing.T) {
	network, err := ParseSandboxNetwork("gruent-system:4222, 10.1.2.3:8200, [fd00::1]:4317", "203.0.113.7, 2001:db8::/32")
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(network.policy("gruent-runtime"))
	var policy struct {
		Spec struct {
			PodSelector struct {
				MatchLabels map[string]string `json:"matchLabels"`
			} `json:"podSelector"`
			PolicyTypes []string `json:"policyTypes"`
			Ingress     []any    `json:"ingress"`
		} `json:"spec"`
	}
	if err := json.Unmarshal(encoded, &policy); err != nil {
		t.Fatal(err)
	}
	if policy.Spec.PodSelector.MatchLabels[LabelEnvironment] != "sandbox" {
		t.Errorf("the policy selects %v", policy.Spec.PodSelector.MatchLabels)
	}
	if !slices.Equal(policy.Spec.PolicyTypes, []string{"Ingress", "Egress"}) || len(policy.Spec.Ingress) != 0 {
		t.Errorf("incoming connections are not blocked: %s", encoded)
	}
	for _, want := range []string{
		`"10.0.0.0/8"`, `"169.254.0.0/16"`, `"fc00::/7"`, `"203.0.113.7/32"`, `"2001:db8::/32"`,
		`{"ipBlock":{"cidr":"10.1.2.3/32"}}`, `{"ipBlock":{"cidr":"fd00::1/128"}}`,
		`{"namespaceSelector":{"matchLabels":{"kubernetes.io/metadata.name":"gruent-system"}}}`,
	} {
		if !strings.Contains(string(encoded), want) {
			t.Errorf("the policy does not contain %s:\n%s", want, encoded)
		}
	}
}

func TestParseSandboxNetworkRejectsInvalidSettings(t *testing.T) {
	for _, setting := range [][2]string{
		{"gruent-system", ""}, {"gruent-system:0", ""}, {"nats.internal:4222", ""}, {":4222", ""},
		{"", "10.0.0.0/99"}, {"", "internal"}, {"", "0.0.0.0/0"}, {"", "::ffff:0:0/96"},
	} {
		if _, err := ParseSandboxNetwork(setting[0], setting[1]); err == nil {
			t.Errorf("accepted allowed %q, denied %q", setting[0], setting[1])
		}
	}
}
