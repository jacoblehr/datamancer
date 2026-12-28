package exporter

import (
	"testing"

	"datamancer/src/backend/domain"
)

func TestParquetTargetDisablesExtensionAutoload(t *testing.T) {
	db, err := openSQLTarget(domain.DatasetSource{Type: domain.DatasetSourceParquet})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var install, load bool
	if err := db.QueryRow(
		"SELECT current_setting('autoinstall_known_extensions'), current_setting('autoload_known_extensions')",
	).Scan(&install, &load); err != nil {
		t.Fatal(err)
	}
	if install || load {
		t.Fatalf("autoinstall = %v, autoload = %v; want both false", install, load)
	}
}
