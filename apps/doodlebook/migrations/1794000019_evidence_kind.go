package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

// Evidence archives need one more agentEvents.kind value. The original
// migration cannot be edited in place: an existing pb_data has already recorded
// it as applied, so the value must be added by a new migration.
func init() {
	m.Register(upEvidenceKind, downEvidenceKind)
}

func upEvidenceKind(app core.App) error {
	events, err := app.FindCollectionByNameOrId("agentEvents")
	if err != nil {
		return err
	}
	field := events.Fields.GetByName("kind")
	selectField, ok := field.(*core.SelectField)
	if !ok {
		return nil
	}
	for _, value := range selectField.Values {
		if value == "plan.evidence" {
			return nil
		}
	}
	selectField.Values = append(selectField.Values, "plan.evidence")
	return app.Save(events)
}

func downEvidenceKind(app core.App) error {
	events, err := app.FindCollectionByNameOrId("agentEvents")
	if err != nil {
		return err
	}
	field := events.Fields.GetByName("kind")
	selectField, ok := field.(*core.SelectField)
	if !ok {
		return nil
	}
	kept := make([]string, 0, len(selectField.Values))
	for _, value := range selectField.Values {
		if value != "plan.evidence" {
			kept = append(kept, value)
		}
	}
	selectField.Values = kept
	return app.Save(events)
}
