package database

import (
	"path/filepath"
	"testing"
)

func TestMigrateClearsLegacyPluginDefaultInstallFlags(t *testing.T) {
	db, err := NewDB(filepath.Join(t.TempDir(), "database.db"))
	if err != nil {
		t.Fatalf("NewDB returned error: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if _, err := db.GetConn().Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    INTEGER PRIMARY KEY,
			desc       TEXT NOT NULL DEFAULT '',
			applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`); err != nil {
		t.Fatalf("create schema_migrations returned error: %v", err)
	}
	tx, err := db.conn.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, migration := range migrations {
		if migration.version > 16 {
			break
		}
		if err := applyMigration(tx, migration); err != nil {
			t.Fatalf("apply migration %d returned error: %v", migration.version, err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.GetConn().Exec(`
		INSERT INTO browser_extensions (extension_id, name, install_dir, enabled, default_install)
		VALUES (?, ?, ?, 1, 1)`, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "legacy", "legacy"); err != nil {
		t.Fatalf("insert legacy extension returned error: %v", err)
	}

	if err := db.Migrate(); err != nil {
		t.Fatalf("Migrate returned error: %v", err)
	}

	var defaultInstall int
	if err := db.GetConn().QueryRow(`
		SELECT default_install FROM browser_extensions WHERE extension_id = ?`, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa").Scan(&defaultInstall); err != nil {
		t.Fatalf("query default_install returned error: %v", err)
	}
	if defaultInstall != 0 {
		t.Fatalf("default_install = %d, want 0 after legacy cleanup", defaultInstall)
	}
}

func TestMigrateDefaultsNewPluginsToManualInstall(t *testing.T) {
	db, err := NewDB(filepath.Join(t.TempDir(), "database.db"))
	if err != nil {
		t.Fatalf("NewDB returned error: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatalf("Migrate returned error: %v", err)
	}

	if _, err := db.GetConn().Exec(`
		INSERT INTO browser_extensions (extension_id, name, install_dir, enabled)
		VALUES (?, ?, ?, 1)`, "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "new", "new"); err != nil {
		t.Fatalf("insert new extension returned error: %v", err)
	}

	var defaultInstall int
	if err := db.GetConn().QueryRow(`
		SELECT default_install FROM browser_extensions WHERE extension_id = ?`, "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb").Scan(&defaultInstall); err != nil {
		t.Fatalf("query default_install returned error: %v", err)
	}
	if defaultInstall != 0 {
		t.Fatalf("default_install = %d, want 0 for a newly stored plugin", defaultInstall)
	}
}

func TestUpgradeBrowserSchemas(t *testing.T) {
	for _, tc := range []struct {
		name    string
		version int
		backend bool
	}{
		{"pre19", 18, false}, {"v198", 19, true}, {"dev19", 19, false}, {"dev20", 20, false}, {"dev21", 21, false}, {"mixed", 21, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			path := filepath.Join(t.TempDir(), "app.db")
			db, err := NewDB(path)
			must(err)
			defer db.Close()
			tx, err := db.conn.Begin()
			must(err)
			defer tx.Rollback()
			exec := func(query string) { t.Helper(); _, err := tx.Exec(query); must(err) }
			exec("CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY,desc TEXT,applied_at DATETIME DEFAULT CURRENT_TIMESTAMP)")
			for _, m := range migrations {
				if m.version > tc.version {
					break
				}
				if m.version == 19 && tc.backend {
					exec("ALTER TABLE browser_cores ADD COLUMN fingerprint_backend TEXT NOT NULL DEFAULT ''")
					exec("INSERT INTO schema_migrations(version,desc) VALUES(19,'Independent fingerprint backend per core')")
				} else {
					must(applyMigration(tx, m))
				}
			}
			exec("INSERT INTO browser_cores(core_id,core_name,core_path) VALUES('c','kernel','old-path')")
			if tc.backend {
				exec("UPDATE browser_cores SET fingerprint_backend='clearcote'")
			}
			exec(`INSERT INTO browser_profiles(profile_id,profile_name,core_id,user_data_dir,fingerprint_args,created_at,updated_at)
 VALUES('p','old','c','linked','["--fingerprint=12345"]','old','old')`)
			if tc.version >= 20 {
				exec("INSERT INTO browser_profile_network_policy(profile_id,fail_closed,webrtc_mode,dns_mode) VALUES('p',1,'restricted','proxy')")
			}
			if tc.version >= 19 && !tc.backend {
				exec("INSERT INTO browser_profile_environment_identity(profile_id,environment_id) VALUES('p','stable')")
			}
			must(tx.Commit())
			must(db.Migrate())
			must(db.Migrate())
			var backend, dir, raw, rtc, dns string
			var fail int
			must(db.conn.QueryRow(`SELECT fingerprint_backend,user_data_dir,fingerprint_args,webrtc_mode,dns_mode,fail_closed
 FROM browser_profiles JOIN browser_cores USING(core_id) JOIN browser_profile_network_policy USING(profile_id)
 LEFT JOIN browser_profile_environment_identity USING(profile_id) LEFT JOIN browser_profile_environment_template USING(profile_id)`).Scan(&backend, &dir, &raw, &rtc, &dns, &fail))
			if dir != "linked" || raw != `["--fingerprint=12345"]` || tc.backend && backend != "clearcote" || !tc.backend && backend != "" {
				t.Fatal("profile or core changed")
			}
			if tc.version < 20 && (rtc != "native" || fail != 0 || dns != "inherit") || tc.version >= 20 && (rtc != "restricted" || fail != 1 || dns != "proxy") {
				t.Fatal("policy changed")
			}
			if tc.version >= 19 && !tc.backend {
				var id string
				must(db.conn.QueryRow("SELECT environment_id FROM browser_profile_environment_identity").Scan(&id))
				if id != "stable" {
					t.Fatal(id)
				}
			}
			files, err := filepath.Glob(path + ".pre-*.bak")
			must(err)
			if len(files) != 1 {
				t.Fatal(files)
			}
			backup, err := NewDB(files[0])
			must(err)
			defer backup.Close()
			var v int
			must(backup.conn.QueryRow("SELECT MAX(version) FROM schema_migrations").Scan(&v))
			if v != tc.version {
				t.Fatal(v)
			}
			must(backup.conn.QueryRow("SELECT user_data_dir FROM browser_profiles WHERE profile_id='p'").Scan(&dir))
			if dir != "linked" {
				t.Fatal(dir)
			}
		})
	}
}
