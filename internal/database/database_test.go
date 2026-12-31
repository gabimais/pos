package database

import (
	"path/filepath"
	"testing"
)

func TestOpenAndHealth(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open() erro: %v", err)
	}
	defer db.Close()
	if err := Health(db); err != nil {
		t.Fatalf("Health() erro: %v", err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM roles`).Scan(&count); err != nil {
		t.Fatalf("consulta de roles: %v", err)
	}
	if count != 3 {
		t.Fatalf("esperados 3 papéis, obtidos %d", count)
	}
}
