package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		settings := app.Settings()

		settings.Meta.AppName = "DoodleBook"
		settings.Meta.HideControls = true
		settings.Meta.AccentColor = "#7445FF"

		return app.Save(settings)
	}, nil)
}
