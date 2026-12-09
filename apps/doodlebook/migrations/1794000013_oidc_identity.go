package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(upOIDCIdentity, downOIDCIdentity)
}

func upOIDCIdentity(app core.App) error {
	keys := ensureCollection(app, "oidcKeys", "pbc_dlbk_oidc_keys")
	setMaintainerOnlyRules(keys)
	addFieldIfMissing(&keys.Fields, &core.TextField{Name: "kid", Required: true, Max: 80})
	addFieldIfMissing(&keys.Fields, &core.TextField{Name: "privateKeyPem", Required: true, Max: 10000})
	addFieldIfMissing(&keys.Fields, &core.TextField{Name: "publicKeyPem", Required: true, Max: 4000})
	addFieldIfMissing(&keys.Fields, &core.SelectField{Name: "status", Required: true, Values: []string{"active", "retiring", "retired"}, MaxSelect: 1})
	addFieldIfMissing(&keys.Fields, &core.TextField{Name: "expiresAt", Max: 64})
	addFieldIfMissing(&keys.Fields, &core.TextField{Name: "retiredAt", Max: 64})
	addAutodatesIfMissing(&keys.Fields)
	keys.AddIndex("idx_dlbk_oidc_keys_kid", true, "kid", "")
	if err := app.Save(keys); err != nil {
		return err
	}

	tenants := ensureCollection(app, "oidcTenants", "pbc_dlbk_oidc_tenants")
	setMaintainerOnlyRules(tenants)
	addFieldIfMissing(&tenants.Fields, &core.TextField{Name: "slug", Required: true, Max: 80})
	addFieldIfMissing(&tenants.Fields, &core.TextField{Name: "name", Required: true, Max: 128})
	addFieldIfMissing(&tenants.Fields, &core.SelectField{Name: "status", Required: true, Values: []string{"active", "suspended", "deleted"}, MaxSelect: 1})
	addFieldIfMissing(&tenants.Fields, &core.JSONField{Name: "settings", MaxSize: 100000})
	addAutodatesIfMissing(&tenants.Fields)
	tenants.AddIndex("idx_dlbk_oidc_tenants_slug", true, "slug", "")
	if err := app.Save(tenants); err != nil {
		return err
	}

	members := ensureCollection(app, "oidcMemberships", "pbc_dlbk_oidc_members")
	setMaintainerOnlyRules(members)
	addFieldIfMissing(&members.Fields, &core.TextField{Name: "tenantId", Required: true, Max: 64})
	addFieldIfMissing(&members.Fields, &core.TextField{Name: "userId", Required: true, Max: 64})
	addFieldIfMissing(&members.Fields, &core.SelectField{Name: "role", Required: true, Values: []string{"owner", "admin", "member", "viewer"}, MaxSelect: 1})
	addFieldIfMissing(&members.Fields, &core.TextField{Name: "invitedBy", Max: 64})
	addAutodatesIfMissing(&members.Fields)
	members.AddIndex("idx_dlbk_oidc_member_tu", true, "tenantId, userId", "")
	if err := app.Save(members); err != nil {
		return err
	}

	clients := ensureCollection(app, "oidcClients", "pbc_dlbk_oidc_clients")
	setMaintainerOnlyRules(clients)
	addFieldIfMissing(&clients.Fields, &core.TextField{Name: "tenantId", Required: true, Max: 64})
	addFieldIfMissing(&clients.Fields, &core.TextField{Name: "clientId", Required: true, Max: 80})
	addFieldIfMissing(&clients.Fields, &core.TextField{Name: "clientSecretHash", Max: 128})
	addFieldIfMissing(&clients.Fields, &core.TextField{Name: "name", Required: true, Max: 128})
	addFieldIfMissing(&clients.Fields, &core.JSONField{Name: "redirectUris", MaxSize: 100000})
	addFieldIfMissing(&clients.Fields, &core.JSONField{Name: "scopes", MaxSize: 50000})
	addFieldIfMissing(&clients.Fields, &core.JSONField{Name: "grantTypes", MaxSize: 50000})
	addFieldIfMissing(&clients.Fields, &core.TextField{Name: "tokenEndpointAuthMethod", Max: 64})
	addFieldIfMissing(&clients.Fields, &core.SelectField{Name: "status", Required: true, Values: []string{"active", "deleted"}, MaxSelect: 1})
	addAutodatesIfMissing(&clients.Fields)
	clients.AddIndex("idx_dlbk_oidc_clients_cid", true, "clientId", "")
	if err := app.Save(clients); err != nil {
		return err
	}

	codes := ensureCollection(app, "oidcAuthCodes", "pbc_dlbk_oidc_codes")
	setInternalOnlyRules(codes)
	addFieldIfMissing(&codes.Fields, &core.TextField{Name: "clientId", Required: true, Max: 80})
	addFieldIfMissing(&codes.Fields, &core.TextField{Name: "userId", Required: true, Max: 64})
	addFieldIfMissing(&codes.Fields, &core.TextField{Name: "tenantId", Required: true, Max: 64})
	addFieldIfMissing(&codes.Fields, &core.TextField{Name: "codeHash", Required: true, Max: 128})
	addFieldIfMissing(&codes.Fields, &core.TextField{Name: "codeChallenge", Required: true, Max: 256})
	addFieldIfMissing(&codes.Fields, &core.SelectField{Name: "codeChallengeMethod", Required: true, Values: []string{"S256", "plain"}, MaxSelect: 1})
	addFieldIfMissing(&codes.Fields, &core.JSONField{Name: "scopes", MaxSize: 50000})
	addFieldIfMissing(&codes.Fields, &core.TextField{Name: "redirectUri", Required: true, Max: 1000})
	addFieldIfMissing(&codes.Fields, &core.TextField{Name: "nonce", Max: 256})
	addFieldIfMissing(&codes.Fields, &core.BoolField{Name: "used"})
	addFieldIfMissing(&codes.Fields, &core.TextField{Name: "expiresAt", Required: true, Max: 64})
	addAutodatesIfMissing(&codes.Fields)
	codes.AddIndex("idx_dlbk_oidc_codes_hash", true, "codeHash", "")
	if err := app.Save(codes); err != nil {
		return err
	}

	tokens := ensureCollection(app, "oidcTokens", "pbc_dlbk_oidc_tokens")
	setInternalOnlyRules(tokens)
	addFieldIfMissing(&tokens.Fields, &core.TextField{Name: "clientId", Required: true, Max: 80})
	addFieldIfMissing(&tokens.Fields, &core.TextField{Name: "userId", Required: true, Max: 64})
	addFieldIfMissing(&tokens.Fields, &core.TextField{Name: "tenantId", Required: true, Max: 64})
	addFieldIfMissing(&tokens.Fields, &core.TextField{Name: "accessTokenHash", Required: true, Max: 128})
	addFieldIfMissing(&tokens.Fields, &core.TextField{Name: "refreshTokenHash", Max: 128})
	addFieldIfMissing(&tokens.Fields, &core.JSONField{Name: "scopes", MaxSize: 50000})
	addFieldIfMissing(&tokens.Fields, &core.BoolField{Name: "revoked"})
	addFieldIfMissing(&tokens.Fields, &core.TextField{Name: "accessExpiresAt", Max: 64})
	addFieldIfMissing(&tokens.Fields, &core.TextField{Name: "refreshExpiresAt", Max: 64})
	addAutodatesIfMissing(&tokens.Fields)
	tokens.AddIndex("idx_dlbk_oidc_tokens_acc", false, "accessTokenHash", "")
	tokens.AddIndex("idx_dlbk_oidc_tokens_ref", false, "refreshTokenHash", "")
	if err := app.Save(tokens); err != nil {
		return err
	}

	apiKeys := ensureCollection(app, "oidcApiKeys", "pbc_dlbk_oidc_apikeys")
	setMaintainerOnlyRules(apiKeys)
	addFieldIfMissing(&apiKeys.Fields, &core.TextField{Name: "tenantId", Required: true, Max: 64})
	addFieldIfMissing(&apiKeys.Fields, &core.TextField{Name: "userId", Required: true, Max: 64})
	addFieldIfMissing(&apiKeys.Fields, &core.TextField{Name: "appId", Required: true, Max: 64})
	addFieldIfMissing(&apiKeys.Fields, &core.TextField{Name: "label", Required: true, Max: 128})
	addFieldIfMissing(&apiKeys.Fields, &core.TextField{Name: "prefix", Required: true, Max: 32})
	addFieldIfMissing(&apiKeys.Fields, &core.TextField{Name: "keyHash", Required: true, Max: 128})
	addFieldIfMissing(&apiKeys.Fields, &core.TextField{Name: "last4", Required: true, Max: 8})
	addFieldIfMissing(&apiKeys.Fields, &core.JSONField{Name: "scopes", MaxSize: 50000})
	addFieldIfMissing(&apiKeys.Fields, &core.SelectField{Name: "status", Required: true, Values: []string{"active", "revoked"}, MaxSelect: 1})
	addFieldIfMissing(&apiKeys.Fields, &core.TextField{Name: "expiresAt", Max: 64})
	addFieldIfMissing(&apiKeys.Fields, &core.TextField{Name: "revokedAt", Max: 64})
	addFieldIfMissing(&apiKeys.Fields, &core.TextField{Name: "lastUsedAt", Max: 64})
	addAutodatesIfMissing(&apiKeys.Fields)
	apiKeys.AddIndex("idx_dlbk_oidc_apikey_hash", true, "keyHash", "")
	if err := app.Save(apiKeys); err != nil {
		return err
	}

	audit := ensureCollection(app, "oidcAudit", "pbc_dlbk_oidc_audit")
	audit.ListRule = stringPtr(maintainerRule)
	audit.ViewRule = stringPtr(maintainerRule)
	addFieldIfMissing(&audit.Fields, &core.TextField{Name: "tenantId", Max: 64})
	addFieldIfMissing(&audit.Fields, &core.TextField{Name: "actorId", Max: 64})
	addFieldIfMissing(&audit.Fields, &core.TextField{Name: "action", Required: true, Max: 80})
	addFieldIfMissing(&audit.Fields, &core.TextField{Name: "targetType", Max: 64})
	addFieldIfMissing(&audit.Fields, &core.TextField{Name: "targetId", Max: 64})
	addFieldIfMissing(&audit.Fields, &core.JSONField{Name: "metadata", MaxSize: 100000})
	addFieldIfMissing(&audit.Fields, &core.TextField{Name: "prevHash", Required: true, Max: 128})
	addFieldIfMissing(&audit.Fields, &core.TextField{Name: "entryHash", Required: true, Max: 128})
	addAutodatesIfMissing(&audit.Fields)
	audit.AddIndex("idx_dlbk_oidc_audit_tenant", false, "tenantId", "")
	return app.Save(audit)
}

func downOIDCIdentity(app core.App) error {
	names := []string{"oidcAudit", "oidcApiKeys", "oidcTokens", "oidcAuthCodes", "oidcClients", "oidcMemberships", "oidcTenants", "oidcKeys"}
	for _, name := range names {
		if c, err := app.FindCollectionByNameOrId(name); err == nil {
			if err := app.Delete(c); err != nil {
				return err
			}
		}
	}
	return nil
}

func ensureCollection(app core.App, name, id string) *core.Collection {
	if c, err := app.FindCollectionByNameOrId(name); err == nil {
		return c
	}
	return core.NewBaseCollection(name, id)
}

func setMaintainerOnlyRules(c *core.Collection) {
	c.ListRule = stringPtr(maintainerRule)
	c.ViewRule = stringPtr(maintainerRule)
	c.CreateRule = stringPtr(maintainerRule)
	c.UpdateRule = stringPtr(maintainerRule)
	c.DeleteRule = stringPtr(maintainerRule)
}

func setInternalOnlyRules(c *core.Collection) {
	c.ListRule = nil
	c.ViewRule = nil
	c.CreateRule = nil
	c.UpdateRule = nil
	c.DeleteRule = nil
}
