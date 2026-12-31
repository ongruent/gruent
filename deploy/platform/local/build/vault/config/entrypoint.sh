#!/bin/sh

# Set environment variables for Vault
export VAULT_ADDR='http://127.0.0.1:8200'
export VAULT_INIT_FILE='/mnt/vault/file/init.json'

# Clear the readiness marker from any previous run of this container
rm -f /tmp/vault-ready

# Start Vault server in the background
vault server -config=/vault/config/vault.hcl &

# Wait for Vault to be ready
while ! wget -q --spider http://127.0.0.1:8200/sys/health; do
  echo "Waiting for Vault to be ready..."
  sleep 2
done

echo "Vault server is online and ready"
vault status -format=json

# Check if the init file exists
if [ -f "$VAULT_INIT_FILE" ]; then
  echo "Vault init file exists. Loading unseal key and root token from $VAULT_INIT_FILE"
  UNSEAL_KEY=$(jq -r ".unseal_keys_b64[0]" "$VAULT_INIT_FILE")
  ROOT_TOKEN=$(jq -r ".root_token" "$VAULT_INIT_FILE")
  export UNSEAL_KEY
  export ROOT_TOKEN
else
  echo "Vault init file does not exist. Checking if Vault is initialized."
  # Check if Vault is initialized
  if [ "$(vault status -format=json | grep -o '"initialized": false')" ]; then
    echo "Initializing Vault"
    vault operator init -key-shares=1 -key-threshold=1 -format=json > "$VAULT_INIT_FILE"
    UNSEAL_KEY=$(jq -r ".unseal_keys_b64[0]" "$VAULT_INIT_FILE")
    ROOT_TOKEN=$(jq -r ".root_token" "$VAULT_INIT_FILE")
    export UNSEAL_KEY
    export ROOT_TOKEN
  else
    echo "Vault is already initialized but no init file exists. Exiting."
    exit 1
  fi
fi

# Unseal Vault
vault operator unseal "$UNSEAL_KEY"

# Login using the root token
vault login "$ROOT_TOKEN"

# Check if Userpass auth is already enabled
if vault auth list | grep -q "userpass/"; then
  echo "Userpass auth method is already enabled."
else
  echo "Enabling Userpass auth method..."
  vault auth enable userpass
fi

# Create EMQX user and policy
vault write auth/userpass/users/emqx password=gruent policies=emqx-container

echo '
path "kv/*" {
  capabilities = ["read", "list"]
}
' | vault policy write emqx-container -

# Create a rules-engine services user and policy
vault write auth/userpass/users/rules-engine password=gruent policies=rules-engine

echo '
path "kv/spaces/*" {
  capabilities = ["read"]
}

path "kv/certs/*" {
  capabilities = ["read"]
}
' | vault policy write rules-engine -

# Create HTTP API user and policy
vault write auth/userpass/users/http-api password=gruent policies=http-api

echo '
path "kv/spaces/*" {
  capabilities = ["create", "read", "update", "patch", "delete", "list"]
}

path "kv/certs/*" {
  capabilities = ["create", "read", "update", "patch", "delete", "list"]
}

path "pki/cert/ca" {
  capabilities = ["read"]
}

path "pki/issue/*" {
  capabilities = ["create", "read", "update", "patch", "delete", "list"]
}
' | vault policy write http-api -

# Create a runtime workers user and policy. Workers resolve the secrets of their channel's connections.
vault write auth/userpass/users/runtime password=gruent policies=runtime

echo '
path "kv/spaces/*" {
  capabilities = ["read"]
}
' | vault policy write runtime -

# Create the token role of sandbox workers. Each token's entity alias is a space ID, and the policy only allows
# reading that space's secrets. The aliases belong to the token auth method, so the policy names its accessor.
TOKEN_ACCESSOR=$(vault auth list -format=json | jq -r '.["token/"].accessor')

echo "
path \"kv/spaces/{{identity.entity.aliases.$TOKEN_ACCESSOR.name}}\" {
  capabilities = [\"read\"]
}
" | vault policy write runtime-sandbox -

vault write auth/token/roles/runtime-sandbox \
  allowed_policies=runtime-sandbox \
  allowed_entity_aliases='*' \
  orphan=true \
  renewable=false \
  token_no_default_policy=true \
  token_explicit_max_ttl=1h

# Create a controller user and policy. The controller creates the tokens of sandbox workers.
vault write auth/userpass/users/controller password=gruent policies=controller token_ttl=5m token_max_ttl=5m

echo '
path "auth/token/create/runtime-sandbox" {
  capabilities = ["update"]
}
' | vault policy write controller -

# Setup KV engine
/vault/config/setup_vault_kv.sh

# Setup PKI engine
/vault/config/setup_vault_pki.sh

# Signal readiness to the container healthcheck once Vault is unsealed
if vault status >/dev/null; then
  touch /tmp/vault-ready
else
  echo "Vault is not unsealed; the container will remain unhealthy"
fi

# Keep the container running
tail -f /dev/null
