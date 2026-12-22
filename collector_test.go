// Copyright 2024 The Prometheus Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific langu
package main

import (
	"testing"

	"log/slog"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/go-cmp/cmp"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
)

type labelMap map[string]string

type MetricResult struct {
	Labels     labelMap
	Value      float64
	MetricType dto.MetricType
}

func readMetric(m prometheus.Metric) MetricResult {
	pb := &dto.Metric{}
	m.Write(pb)
	labels := make(labelMap, len(pb.Label))
	for _, v := range pb.Label {
		labels[v.GetName()] = v.GetValue()
	}
	if pb.Gauge != nil {
		return MetricResult{Labels: labels, Value: pb.GetGauge().GetValue(), MetricType: dto.MetricType_GAUGE}
	}
	if pb.Counter != nil {
		return MetricResult{Labels: labels, Value: pb.GetCounter().GetValue(), MetricType: dto.MetricType_COUNTER}
	}
	if pb.Untyped != nil {
		return MetricResult{Labels: labels, Value: pb.GetUntyped().GetValue(), MetricType: dto.MetricType_UNTYPED}
	}
	panic("Unsupported metric type")
}

func TestQueryShowList(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Error opening a stub db connection: %s", err)
	}
	defer db.Close()

	rows := sqlmock.NewRows([]string{"key", "value"}).
		AddRow("dns_queries", -1).
		AddRow("databases", 1).
		AddRow("pools", 0).
		AddRow("users", 2)

	mock.ExpectQuery("SHOW LISTS;").WillReturnRows(rows)
	logger := &slog.Logger{}

	ch := make(chan prometheus.Metric)
	go func() {
		defer close(ch)
		if err := queryShowLists(ch, db, logger); err != nil {
			t.Errorf("Error running queryShowList: %s", err)
		}
	}()

	expected := []MetricResult{
		{Labels: labelMap{}, MetricType: dto.MetricType_GAUGE, Value: -1},
		{Labels: labelMap{}, MetricType: dto.MetricType_GAUGE, Value: 1},
		{Labels: labelMap{}, MetricType: dto.MetricType_GAUGE, Value: 0},
		{Labels: labelMap{}, MetricType: dto.MetricType_GAUGE, Value: 2},
	}

	for _, expect := range expected {
		m := readMetric(<-ch)
		if diff := cmp.Diff(expect, m); diff != "" {
			t.Errorf("unexpected metric:\n%s", diff)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("there were unfulfilled exceptions: %s", err)
	}
}

func TestQueryShowConfig(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Error opening a stub db connection: %s", err)
	}
	defer db.Close()

	rows := sqlmock.NewRows([]string{"key", "value", "default", "changeable"}).
		AddRow("max_client_conn", 1900, 100, true).
		AddRow("max_user_connections", 100, 100, true).
		AddRow("auth_type", "md5", "md5", true).
		AddRow("client_tls_ciphers", "default", "default", "yes")

	mock.ExpectQuery("SHOW CONFIG;").WillReturnRows(rows)
	logger := &slog.Logger{}

	ch := make(chan prometheus.Metric)
	go func() {
		defer close(ch)
		if err := queryShowConfig(ch, db, logger); err != nil {
			t.Errorf("Error running queryShowConfig: %s", err)
		}
	}()

	expected := []MetricResult{
		{Labels: labelMap{}, MetricType: dto.MetricType_GAUGE, Value: 1900},
		{Labels: labelMap{}, MetricType: dto.MetricType_GAUGE, Value: 100},
	}
	for _, expect := range expected {
		m := readMetric(<-ch)
		if diff := cmp.Diff(expect, m); diff != "" {
			t.Errorf("unexpected metric:\n%s", diff)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("there were unfulfilled exceptions: %s", err)
	}
}

func TestQueryShowClients(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Error opening a stub db connection: %s", err)
	}
	defer db.Close()

	rows := sqlmock.NewRows([]string{"type", "user", "database", "state", "addr",
		"port", "local_addr", "local_port", "connect_time", "request_time",
		"wait", "wait_us", "close_needed", "ptr", "link", "remote_pid", "tls", "application_name"}).
		AddRow("C", "alice", "mydb", "active", "10.0.0.1", 5432, "10.0.0.2", 6432,
			"2024-01-01", "2024-01-01", 0, 0, 0, "0x0", "", 0, "", "myapp").
		AddRow("C", "alice", "mydb", "active", "10.0.0.3", 5432, "10.0.0.2", 6432,
			"2024-01-01", "2024-01-01", 0, 0, 0, "0x1", "", 0, "", "myapp").
		AddRow("C", "bob", "mydb", "idle", "10.0.0.4", 5432, "10.0.0.2", 6432,
			"2024-01-01", "2024-01-01", 0, 0, 0, "0x2", "", 0, "", "otherapp")

	mock.ExpectQuery("SHOW CLIENTS;").WillReturnRows(rows)
	logger := slog.Default()

	ch := make(chan prometheus.Metric)
	go func() {
		defer close(ch)
		if err := queryShowClients(ch, db, logger); err != nil {
			t.Errorf("Error running queryShowClients: %s", err)
		}
	}()

	results := []MetricResult{}
	for m := range ch {
		results = append(results, readMetric(m))
	}

	if got := len(results); got != 2 {
		t.Errorf("expected %d, got %d", got, 2)
	}
	found := map[string]float64{}
	for _, r := range results {
		key := r.Labels["user"] + "/" + r.Labels["application_name"] + "/" + r.Labels["state"]
		found[key] = r.Value
	}
	if got := found["alice/myapp/active"]; got != 2 {
		t.Errorf("expected %f, got %d", got, 2)
	}
	if got := found["bob/otherapp/idle"]; got != 1 {
		t.Errorf("expected %f, got %d", got, 2)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("there were unfulfilled expectations: %s", err)
	}
}

func TestQueryShowClientsNoApplicationName(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Error opening a stub db connection: %s", err)
	}
	defer db.Close()

	// Simulate PgBouncer < 1.18 which does not expose application_name
	rows := sqlmock.NewRows([]string{"type", "user", "database", "state", "addr",
		"port", "local_addr", "local_port", "connect_time", "request_time",
		"wait", "wait_us", "close_needed", "ptr", "link", "remote_pid", "tls"}).
		AddRow("C", "alice", "mydb", "active", "10.0.0.1", 5432, "10.0.0.2", 6432,
			"2024-01-01", "2024-01-01", 0, 0, 0, "0x0", "", 0, "").
		AddRow("C", "alice", "mydb", "active", "10.0.0.3", 5432, "10.0.0.2", 6432,
			"2024-01-01", "2024-01-01", 0, 0, 0, "0x1", "", 0, "")

	mock.ExpectQuery("SHOW CLIENTS;").WillReturnRows(rows)
	logger := slog.Default()

	ch := make(chan prometheus.Metric)
	go func() {
		defer close(ch)
		if err := queryShowClients(ch, db, logger); err != nil {
			t.Errorf("Error running queryShowClients without application_name: %s", err)
		}
	}()

	results := []MetricResult{}
	for m := range ch {
		results = append(results, readMetric(m))
	}

	if got := len(results); got != 1 {
		t.Errorf("expected results %d, got %d", got, 2)
	}
	if got := results[0].Value; got != 2 {
		t.Errorf("expected value %f, got %d", got, 2)
	}
	if diff := cmp.Diff(results[0].Labels["application_name"], ""); diff != "" {
		t.Errorf("expected label value for application_name:\n%s", diff)
	}
	if diff := cmp.Diff(results[0].Labels["user"], "alice"); diff != "" {
		t.Errorf("expected label value for user:\n%s", diff)
	}
	if diff := cmp.Diff(results[0].Labels["state"], "active"); diff != "" {
		t.Errorf("expected label value for state:\n%s", diff)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("there were unfulfilled expectations: %s", err)
	}
}

func TestQueryShowDatabases(t *testing.T) {
	rows := sqlmock.NewRows([]string{"name", "host", "port", "database", "pool_size"}).
		AddRow("pg0_db", "10.10.10.1", "5432", "pg0", 20)

	expected := []MetricResult{
		{Labels: labelMap{"name": "pg0_db", "host": "10.10.10.1", "port": "5432", "database": "pg0", "force_user": "", "pool_mode": ""}, MetricType: dto.MetricType_GAUGE, Value: 20},
	}

	testQueryNamespaceMapping(t, "databases", rows, expected)
}

func TestQueryShowDatabasesReservePool(t *testing.T) {
	// PgBouncer < 1.24 exposes the column as reserve_pool
	rows := sqlmock.NewRows([]string{"name", "host", "port", "database", "reserve_pool"}).
		AddRow("pg0_db", "10.10.10.1", "5432", "pg0", 5)

	expected := []MetricResult{
		{Labels: labelMap{"name": "pg0_db", "host": "10.10.10.1", "port": "5432", "database": "pg0", "force_user": "", "pool_mode": ""}, MetricType: dto.MetricType_GAUGE, Value: 5},
	}

	testQueryNamespaceMapping(t, "databases", rows, expected)
}

func TestQueryShowDatabasesReservePoolSize(t *testing.T) {
	// PgBouncer >= 1.24 renamed the column to reserve_pool_size
	rows := sqlmock.NewRows([]string{"name", "host", "port", "database", "reserve_pool_size"}).
		AddRow("pg0_db", "10.10.10.1", "5432", "pg0", 5)

	expected := []MetricResult{
		{Labels: labelMap{"name": "pg0_db", "host": "10.10.10.1", "port": "5432", "database": "pg0", "force_user": "", "pool_mode": ""}, MetricType: dto.MetricType_GAUGE, Value: 5},
	}

	testQueryNamespaceMapping(t, "databases", rows, expected)
}

func TestQueryShowStats(t *testing.T) {
	// columns are listed in the order PgBouncers exposes them, a value of -1 means pgbouncer_exporter does not expose this value as a metric
	rows := sqlmock.NewRows([]string{"database",
		"server_assignment_count",
		"xact_count", "query_count", "bytes_received", "bytes_sent",
		"xact_time", "query_time", "wait_time", "client_parse_count", "server_parse_count", "bind_count"}).
		AddRow("pg0", -1, 10, 40, 220, 460, 6, 8, 9, 5, 55, 555)

	// expected metrics are returned in the same order as the colums
	expected := []MetricResult{
		{Labels: labelMap{"database": "pg0"}, MetricType: dto.MetricType_COUNTER, Value: -1},   // server_assignment_count
		{Labels: labelMap{"database": "pg0"}, MetricType: dto.MetricType_COUNTER, Value: 10},   // xact_count
		{Labels: labelMap{"database": "pg0"}, MetricType: dto.MetricType_COUNTER, Value: 40},   // query_count
		{Labels: labelMap{"database": "pg0"}, MetricType: dto.MetricType_COUNTER, Value: 220},  // bytes_received
		{Labels: labelMap{"database": "pg0"}, MetricType: dto.MetricType_COUNTER, Value: 460},  // bytes_sent
		{Labels: labelMap{"database": "pg0"}, MetricType: dto.MetricType_COUNTER, Value: 6e-6}, // xact_time
		{Labels: labelMap{"database": "pg0"}, MetricType: dto.MetricType_COUNTER, Value: 8e-6}, // query_time
		{Labels: labelMap{"database": "pg0"}, MetricType: dto.MetricType_COUNTER, Value: 9e-6}, // wait_time
		{Labels: labelMap{"database": "pg0"}, MetricType: dto.MetricType_COUNTER, Value: 5},    // client_parse_count
		{Labels: labelMap{"database": "pg0"}, MetricType: dto.MetricType_COUNTER, Value: 55},   // server_parse_count
		{Labels: labelMap{"database": "pg0"}, MetricType: dto.MetricType_COUNTER, Value: 555},  // bind_count
	}

	testQueryNamespaceMapping(t, "stats_totals", rows, expected)
}

func TestQueryShowPools(t *testing.T) {
	rows := sqlmock.NewRows([]string{"database", "user", "cl_active"}).
		AddRow("pg0", "postgres", 2)

	expected := []MetricResult{
		{Labels: labelMap{"database": "pg0", "user": "postgres"}, MetricType: dto.MetricType_GAUGE, Value: 2},
	}

	testQueryNamespaceMapping(t, "pools", rows, expected)
}

func testQueryNamespaceMapping(t *testing.T, namespaceMapping string, rows *sqlmock.Rows, expected []MetricResult) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Error opening a stub db connection: %s", err)
	}
	defer db.Close()

	mock.ExpectQuery("SHOW " + namespaceMapping + ";").WillReturnRows(rows)

	logger := slog.Default()

	metricMap := makeDescMap(metricMaps, namespace, logger)

	ch := make(chan prometheus.Metric)
	go func() {
		defer close(ch)
		if _, err := queryNamespaceMapping(ch, db, namespaceMapping, metricMap[namespaceMapping], logger); err != nil {
			t.Errorf("Error running queryNamespaceMapping: %s", err)
		}
	}()

	for _, expect := range expected {
		m := readMetric(<-ch)
		if diff := cmp.Diff(expect, m); diff != "" {
			t.Errorf("unxpected metric result:\n%s", diff)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("there were unfulfilled exceptions: %s", err)
	}
}

func TestQueryVersion(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Error opening a stub db connection: %s", err)
	}
	defer db.Close()

	rows := sqlmock.NewRows([]string{"version"}).
		AddRow("PgBouncer 1.23.1")

	mock.ExpectQuery("SHOW VERSION;").WillReturnRows(rows)

	ch := make(chan prometheus.Metric)
	go func() {
		defer close(ch)
		if err := queryVersion(ch, db); err != nil {
			t.Errorf("Error running queryVersion: %s", err)
		}
	}()

	expected := []MetricResult{
		{Labels: labelMap{"version": "PgBouncer 1.23.1"}, MetricType: dto.MetricType_GAUGE, Value: 1},
	}

	for _, expect := range expected {
		m := readMetric(<-ch)
		if diff := cmp.Diff(expect, m); diff != "" {
			t.Errorf("unexpected metric:\n%s", diff)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("there were unfulfilled exceptions: %s", err)
	}
}

// PgBouncer before 1.12 sends the SHOW VERSION output as a NOTICE and
// returns no result columns.
func TestQueryVersionNoColumns(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Error opening a stub db connection: %s", err)
	}
	defer db.Close()

	mock.ExpectQuery("SHOW VERSION;").WillReturnRows(sqlmock.NewRows([]string{}))

	ch := make(chan prometheus.Metric, 1)
	if err := queryVersion(ch, db); err != nil {
		t.Errorf("Error running queryVersion: %s", err)
	}
	close(ch)
	if n := len(ch); n != 0 {
		t.Errorf("expected no metrics, got %d", n)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("there were unfulfilled exceptions: %s", err)
	}
}
