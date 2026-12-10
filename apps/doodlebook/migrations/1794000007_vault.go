package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

const (
	vaultEntriesCollectionId = "pbc_dlbk_vault_entries"
	vaultAuditCollectionId   = "pbc_dlbk_vault_audit"
)

func init() {
	m.Register(upVault, downVault)
}

func upVault(app core.App) error {
	entries, err := app.FindCollectionByNameOrId("vaultEntries")
	if err != nil {
		entries = core.NewBaseCollection("vaultEntries", vaultEntriesCollectionId)
	}
	entries.ListRule = stringPtr(maintainerRule)
	entries.ViewRule = stringPtr(maintainerRule)
	entries.CreateRule = stringPtr(maintainerRule)
	entries.UpdateRule = stringPtr(maintainerRule)
	entries.DeleteRule = stringPtr(maintainerRule)

	addFieldIfMissing(&entries.Fields, &core.RelationField{
		Name:          "project",
		CollectionId:  "pbc_484305853",
		CascadeDelete: false,
		Required:      false,
		MaxSelect:     1,
	})
	addFieldIfMissing(&entries.Fields, &core.TextField{Name: "name", Required: true, Max: 120})
	addFieldIfMissing(&entries.Fields, &core.SelectField{
		Name:      "kind",
		Required:  true,
		Values:    []string{"api_key", "ssh", "coolify", "totp", "generic"},
		MaxSelect: 1,
	})
	addFieldIfMissing(&entries.Fields, &core.TextField{Name: "ciphertext", Required: true, Max: 20000})
	addFieldIfMissing(&entries.Fields, &core.TextField{Name: "totpSecret", Max: 2000})
	addFieldIfMissing(&entries.Fields, &core.TextField{Name: "notes", Max: 2000})
	addAutodatesIfMissing(&entries.Fields)
	entries.AddIndex("idx_dlbk_vault_name_kind", true, "name, kind", "")

	if err := app.Save(entries); err != nil {
		return err
	}

	audit, err := app.FindCollectionByNameOrId("vaultAudit")
	if err != nil {
		audit = core.NewBaseCollection("vaultAudit", vaultAuditCollectionId)
	}
	audit.ListRule = stringPtr(maintainerRule)
	audit.ViewRule = stringPtr(maintainerRule)
	audit.CreateRule = nil
	audit.UpdateRule = nil
	audit.DeleteRule = nil

	addFieldIfMissing(&audit.Fields, &core.TextField{Name: "action", Required: true, Max: 64})
	addFieldIfMissing(&audit.Fields, &core.TextField{Name: "entryId", Max: 64})
	addFieldIfMissing(&audit.Fields, &core.TextField{Name: "actor", Max: 120})
	addFieldIfMissing(&audit.Fields, &core.TextField{Name: "summary", Max: 500})
	addAutodatesIfMissing(&audit.Fields)

	return app.Save(audit)
}

func downVault(app core.App) error {
	for _, name := range []string{"vaultAudit", "vaultEntries"} {
		if c, err := app.FindCollectionByNameOrId(name); err == nil {
			if err := app.Delete(c); err != nil {
				return err
			}
		}
	}
	return nil
}
