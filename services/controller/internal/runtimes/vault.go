package runtimes

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// SpaceTokens issues Vault tokens that can only read one space's secrets.
type SpaceTokens interface {
	SpaceToken(ctx context.Context, spaceID string) (string, error)
}

// VaultSpaceTokens issues space tokens from a Vault token role, with the controller's own userpass login.
//
// The space ID becomes the token's entity alias, and the role's policy is templated on that alias. The
// controller therefore only needs permission to create tokens with the role, not to write policies, which
// would let it grant itself anything. The role also decides how long tokens are valid. See
// services/controller/README.md for the role and policies.
//
// Vault compares aliases case-insensitively. Space IDs have 15 random characters, so two that differ only in
// case are not expected.
type VaultSpaceTokens struct {
	Address  string
	Username string
	Password string
	Role     string
	HTTP     *http.Client
}

// NewVaultSpaceTokens returns an issuer for the token role, or an error if a setting is missing.
func NewVaultSpaceTokens(address, username, password, role string) (*VaultSpaceTokens, error) {
	if address == "" || username == "" || password == "" || role == "" {
		return nil, errors.New("sandbox Vault tokens need an address, username, password and token role")
	}
	if !strings.Contains(address, "://") {
		address = "http://" + address
	}
	return &VaultSpaceTokens{
		Address:  strings.TrimRight(address, "/"),
		Username: username,
		Password: password,
		Role:     role,
		HTTP:     &http.Client{Timeout: 15 * time.Second},
	}, nil
}

// SpaceToken returns a new token that can only read the space's secrets.
func (v *VaultSpaceTokens) SpaceToken(ctx context.Context, spaceID string) (string, error) {
	if spaceID == "" {
		return "", errors.New("a space token needs a space ID")
	}
	login, err := v.authenticate(ctx, "auth/userpass/login/"+url.PathEscape(v.Username), "", object{"password": v.Password})
	if err != nil {
		return "", fmt.Errorf("log in to vault as %s: %w", v.Username, err)
	}
	token, err := v.authenticate(ctx, "auth/token/create/"+url.PathEscape(v.Role), login, object{"entity_alias": spaceID})
	if err != nil {
		return "", fmt.Errorf("create a vault token with role %s: %w", v.Role, err)
	}
	return token, nil
}

// authenticate sends a request that returns a token.
func (v *VaultSpaceTokens) authenticate(ctx context.Context, path, token string, body object) (string, error) {
	encoded, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, v.Address+"/v1/"+path, bytes.NewReader(encoded))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("X-Vault-Token", token)
	}
	response, err := v.HTTP.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	if err != nil {
		return "", err
	}
	var result struct {
		Errors []string `json:"errors"`
		Auth   struct {
			ClientToken string `json:"client_token"`
		} `json:"auth"`
	}
	// The body is never part of an error, since it can contain a token.
	decodeErr := json.Unmarshal(data, &result)
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("vault answered %s: %s", response.Status, strings.Join(result.Errors, "; "))
	}
	if decodeErr != nil || result.Auth.ClientToken == "" {
		return "", errors.New("vault's response has no token")
	}
	return result.Auth.ClientToken, nil
}
