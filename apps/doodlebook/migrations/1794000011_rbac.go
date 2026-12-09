package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

const projectMembersCollectionId = "pbc_dlbk_project_members"

func init() {
	m.Register(upRBAC, downRBAC)
}

func upRBAC(app core.App) error {
	usersCol, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return err
	}

	members, err := app.FindCollectionByNameOrId("projectMembers")
	if err != nil {
		members = core.NewBaseCollection("projectMembers", projectMembersCollectionId)
	}
	members.ListRule = stringPtr(`@request.auth.id != ""`)
	members.ViewRule = stringPtr(`@request.auth.id != ""`)
	members.CreateRule = stringPtr(maintainerRule)
	members.UpdateRule = stringPtr(maintainerRule)
	members.DeleteRule = stringPtr(maintainerRule)

	addFieldIfMissing(&members.Fields, &core.RelationField{
		Name:          "project",
		CollectionId:  "pbc_484305853",
		CascadeDelete: true,
		Required:      true,
		MaxSelect:     1,
	})
	addFieldIfMissing(&members.Fields, &core.RelationField{
		Name:          "user",
		CollectionId:  usersCol.Id,
		CascadeDelete: true,
		Required:      true,
		MaxSelect:     1,
	})
	addFieldIfMissing(&members.Fields, &core.SelectField{
		Name:      "role",
		Required:  true,
		Values:    []string{"admin", "operator", "viewer"},
		MaxSelect: 1,
	})
	addAutodatesIfMissing(&members.Fields)
	members.AddIndex("idx_dlbk_proj_members_pu", true, "project, `user`", "")

	return app.Save(members)
}

func downRBAC(app core.App) error {
	if c, err := app.FindCollectionByNameOrId("projectMembers"); err == nil {
		return app.Delete(c)
	}
	return nil
}
