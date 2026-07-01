package migrate

import (
	"os"

	pkgmigrate "github.com/fiscus/fiscus/pkg/migrate"
)

func Up(databaseURL, migrationsPath string) error {
	return pkgmigrate.Up(databaseURL, migrationsPath)
}

func RunFromArgs(databaseURL, defaultPath string) error {
	path := defaultPath
	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		return Up(databaseURL, path)
	}
	return nil
}
