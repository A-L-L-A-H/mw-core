package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

// Organization-level tickets keep the `<owner>-<number>` id shape that
// `tasks.id` enforces (`^[a-z0-9]+\-[0-9]+$`). Projects already carry
// `tasksCounter`; organizations need the same counter to mint ids for tickets
// that belong to no project.
func init() {
	m.Register(upOrgTaskCounter, downOrgTaskCounter)
}

func upOrgTaskCounter(app core.App) error {
	orgs, err := app.FindCollectionByNameOrId("organizations")
	if err != nil {
		return err
	}
	addFieldIfMissing(&orgs.Fields, &core.NumberField{Name: "tasksCounter", Min: floatPtr(0)})
	return app.Save(orgs)
}

func downOrgTaskCounter(app core.App) error {
	orgs, err := app.FindCollectionByNameOrId("organizations")
	if err != nil {
		return err
	}
	orgs.Fields.RemoveByName("tasksCounter")
	return app.Save(orgs)
}
