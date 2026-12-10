package doodlebook

import (
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// TestPlanSyncSchema guards the S0 migration: the four projection columns exist,
// `urn` is unique for real URNs, and the emptiness of `urn` stays legal so
// non-projected (human) tasks keep working.
func TestPlanSyncSchema(t *testing.T) {
	app := setupMigratedTestApp(t)
	defer app.Cleanup()

	tasksCol, err := app.FindCollectionByNameOrId("tasks")
	if err != nil {
		t.Fatalf("missing tasks collection: %v", err)
	}

	urnField, ok := tasksCol.Fields.GetByName("urn").(*core.TextField)
	if !ok {
		t.Fatal("missing tasks.urn text field")
	}
	// The spec fixes Max 128: real bundle URNs are 75 characters, so anything
	// smaller rejects genuine imports.
	if urnField.Max != 128 {
		t.Fatalf("tasks.urn max = %d, want 128", urnField.Max)
	}

	if _, ok := tasksCol.Fields.GetByName("planId").(*core.TextField); !ok {
		t.Fatal("missing tasks.planId text field")
	}
	if _, ok := tasksCol.Fields.GetByName("ownerFiles").(*core.JSONField); !ok {
		t.Fatal("missing tasks.ownerFiles JSON field")
	}
	evidenceField, ok := tasksCol.Fields.GetByName("evidenceRef").(*core.TextField)
	if !ok {
		t.Fatal("missing tasks.evidenceRef text field")
	}
	if evidenceField.Max < 128 {
		t.Fatalf("tasks.evidenceRef max %d is too small for an evidence path", evidenceField.Max)
	}

	urnUnique := false
	for _, index := range tasksCol.Indexes {
		if !strings.Contains(index, "idx_dlbk_tasks_urn") {
			continue
		}
		if !strings.Contains(strings.ToUpper(index), "UNIQUE") {
			t.Fatalf("urn index is not unique: %s", index)
		}
		if !strings.Contains(index, "urn") {
			t.Fatalf("urn index does not cover urn: %s", index)
		}
		urnUnique = true
	}
	if !urnUnique {
		t.Fatalf("missing unique index on tasks.urn, indexes: %v", tasksCol.Indexes)
	}

	// Two tasks sharing a real urn must be rejected: that is the idempotency key.
	first := newPlanSchemaTask(t, app, tasksCol, planSyncTestURNA)
	if err := app.Save(first); err != nil {
		t.Fatalf("save first urn task: %v", err)
	}
	duplicate := newPlanSchemaTask(t, app, tasksCol, planSyncTestURNA)
	if err := app.Save(duplicate); err == nil {
		t.Fatalf("expected duplicate urn %q to be rejected", planSyncTestURNA)
	}

	// An empty urn must stay legal for every other task in the collection.
	for i := 0; i < 2; i++ {
		if err := app.Save(newPlanSchemaTask(t, app, tasksCol, "")); err != nil {
			t.Fatalf("task %d with empty urn was rejected: %v", i, err)
		}
	}

	// The column must hold the longest supported urn (128) and still enforce the
	// max, so an oversized key cannot be silently truncated.
	maxURN := "urn:" + strings.Repeat("a", 124)
	if len(maxURN) != 128 {
		t.Fatalf("test urn is %d characters, want 128", len(maxURN))
	}
	if err := app.Save(newPlanSchemaTask(t, app, tasksCol, maxURN)); err != nil {
		t.Fatalf("128 character urn was rejected: %v", err)
	}
	overlongURN := "urn:" + strings.Repeat("b", 125)
	if err := app.Save(newPlanSchemaTask(t, app, tasksCol, overlongURN)); err == nil {
		t.Fatalf("%d character urn was accepted, max validation is not enforced", len(overlongURN))
	}
}

func newPlanSchemaTask(t *testing.T, app core.App, tasksCol *core.Collection, urn string) *core.Record {
	t.Helper()

	user, err := app.FindAuthRecordByEmail("users", "regular1@example.com")
	if err != nil {
		t.Fatalf("find test user: %v", err)
	}
	rec := core.NewRecord(tasksCol)
	rec.Set("project", "kbsa9ch7hwyx0ck")
	rec.Set("author", user.Id)
	rec.Set("type", "task")
	rec.Set("status", "todo")
	rec.Set("priority", "medium")
	rec.Set("title", "Schema probe")
	if urn != "" {
		rec.Set("urn", urn)
		rec.Set("planId", planSyncTestPlanID)
	}
	return rec
}
