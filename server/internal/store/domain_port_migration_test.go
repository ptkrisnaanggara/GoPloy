package store

import (
	"testing"

	"github.com/pressly/goose/v3"
)

func TestDomainPortMigrationClearsOnlyTheFilledInDefault(t *testing.T) {
	db, err := OpenDB(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	goose.SetBaseFS(MigrationFS)
	if err := goose.SetDialect("sqlite3"); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpTo(db, "migrations", 23); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA foreign_keys = OFF`); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		id, ports, compose string
		port, want         int
	}{
		{"filled-in", "[8080]", "", 80, 0},
		{"no-ports", "", "", 80, 0},
		{"lists-80", "[8080,80]", "", 80, 80},
		{"chosen", "[8080]", "", 3000, 3000},
		{"stack", "[8080]", "services: {}", 80, 80},
	}
	for _, c := range cases {
		if _, err := db.Exec(`INSERT INTO services (id, project_id, node_id, name, slug, type, ports, compose_file) VALUES (?, 'p', 'n', ?, ?, 'app', ?, ?)`,
			c.id, c.id, c.id, c.ports, c.compose); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO service_domains (id, service_id, domain, port) VALUES (?, ?, ?, ?)`, c.id, c.id, c.id+".example.com", c.port); err != nil {
			t.Fatal(err)
		}
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		var got int
		if err := db.QueryRow(`SELECT port FROM service_domains WHERE id = ?`, c.id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("%s: port %d, want %d", c.id, got, c.want)
		}
	}
}
