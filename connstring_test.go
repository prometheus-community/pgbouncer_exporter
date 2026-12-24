// Copyright 2026 The Prometheus Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"log/slog"
	"net/url"
	"strings"
	"testing"

	"github.com/lib/pq"
)

// parsedDSN renders the parts of a URL connection string the way lib/pq reads
// them: user, password and database name are percent-decoded.
func parsedDSN(t *testing.T, conn string) string {
	t.Helper()
	u, err := url.Parse(conn)
	if err != nil {
		t.Fatalf("url.Parse(%q): %v", conn, err)
	}
	var parts []string
	if db := strings.TrimPrefix(u.Path, "/"); db != "" {
		parts = append(parts, "dbname='"+db+"'")
	}
	if host := u.Hostname(); host != "" {
		parts = append(parts, "host='"+host+"'")
	}
	if u.User != nil {
		if pw, ok := u.User.Password(); ok && pw != "" {
			parts = append(parts, "password='"+pw+"'")
		}
	}
	if port := u.Port(); port != "" {
		parts = append(parts, "port='"+port+"'")
	}
	if m := u.Query().Get("sslmode"); m != "" {
		parts = append(parts, "sslmode='"+m+"'")
	}
	if u.User != nil && u.User.Username() != "" {
		parts = append(parts, "user='"+u.User.Username()+"'")
	}
	return strings.Join(parts, " ")
}

func TestNormalizeConnectionStringPassword(t *testing.T) {
	for _, tt := range []struct {
		name     string
		password string
		want     string
	}{
		{"caret", "a^b", "a^b"},
		{"hash", "a#b", "a#b"},
		{"question mark", "a?b", "a?b"},
		{"slash", "a/b", "a/b"},
		{"backtick", "a`b", "a`b"},
		{"percent", "a%b", "a%b"},
		{"percent followed by a hex digit", "a%2", "a%2"},
		{"bracket", "a[b", "a[b"},
		{"space", "a b", "a b"},
		{"at sign", "a@b", "a@b"},
		{"all of the reported characters", "p^#?/`%[x", "p^#?/`%[x"},
		{"slash and at sign in the database name", "a/b", "a/b"},
		{"already encoded hash", "a%23b", "a#b"},
		{"already encoded percent", "a%25b", "a%b"},
		{"plain", "plain", "plain"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db := "pgbouncer"
			if tt.name == "slash and at sign in the database name" {
				db = "pgbouncer@x"
			}
			in := "postgres://postgres:" + tt.password + "@localhost:6543/" + db + "?sslmode=disable"
			fixed := normalizeConnectionString(in)
			if _, err := pq.NewConnector(fixed); err != nil {
				t.Fatalf("NewConnector(%q): %v", fixed, err)
			}
			got := parsedDSN(t, fixed)
			want := "dbname='" + db + "' host='localhost' password='" + tt.want + "' port='6543' sslmode='disable' user='postgres'"
			if got != want {
				t.Errorf("got %s, want %s", got, want)
			}
		})
	}
}

func TestNormalizeConnectionStringUnchanged(t *testing.T) {
	for _, in := range []string{
		"postgres://postgres:@localhost:6543/pgbouncer?sslmode=disable",
		"postgres://postgres:secret@localhost:6543/pgbouncer?sslmode=disable",
		"postgres://postgres:p%40ss@localhost:6543/pgbouncer?sslmode=disable",
		"postgresql://postgres:secret@localhost/pgbouncer",
		"postgres://localhost:6543/pgbouncer@x",
		"postgres://postgres@localhost/pgbouncer",
		"host=localhost port=6543 user=postgres password=a#b^c dbname=pgbouncer",
		"not a connection string",
	} {
		if got := normalizeConnectionString(in); got != in {
			t.Errorf("normalizeConnectionString(%q) = %q, want it unchanged", in, got)
		}
	}
}

func TestNormalizeConnectionStringPostgresqlScheme(t *testing.T) {
	in := "postgresql://postgres:a#b@localhost/pgbouncer"
	fixed := normalizeConnectionString(in)
	if _, err := pq.NewConnector(fixed); err != nil {
		t.Fatalf("NewConnector(%q): %v", fixed, err)
	}
	got := parsedDSN(t, fixed)
	if want := "dbname='pgbouncer' host='localhost' password='a#b' user='postgres'"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestNewExporterWithSpecialPassword(t *testing.T) {
	if e := NewExporter("postgres://postgres:p^#?/`%[x@localhost:6543/pgbouncer?sslmode=disable", namespace, slog.Default()); e == nil {
		t.Error("NewExporter returned nil for a password with special characters")
	}
}
