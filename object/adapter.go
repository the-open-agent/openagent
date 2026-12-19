// Copyright 2023 The OpenAgent Authors. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package object

import (
	"database/sql"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/beego/beego"
	_ "github.com/denisenkom/go-mssqldb" // mssql
	_ "github.com/go-sql-driver/mysql"   // mysql
	_ "github.com/lib/pq"                // postgres
	"github.com/the-open-agent/openagent/conf"
	"github.com/the-open-agent/openagent/embedsupport"
	moderncsqlite "modernc.org/sqlite"
	"xorm.io/xorm"
)

func init() {
	// modernc.org/sqlite registers as "sqlite"; xorm looks up the "sqlite3" dialect name.
	// Re-register the same pure-Go driver under "sqlite3" so xorm can pair its dialect with the driver.
	sql.Register("sqlite3", &moderncsqlite.Driver{})
}

const defaultMySQLDataSourceName = "root:123456@tcp(localhost:3306)/"

// isUniqueConstraintError reports whether err is a unique-constraint violation
// from any supported database (MySQL: "Duplicate entry", SQLite: "UNIQUE constraint failed").
func isUniqueConstraintError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "Duplicate entry") || strings.Contains(msg, "UNIQUE constraint failed")
}

// maskDSN strips credentials from a DSN, keeping only the host/path portion.
// "user:pass@tcp(host:port)/db" → "tcp(host:port)/db"
func maskDSN(dsn string) string {
	if at := strings.LastIndex(dsn, "@"); at >= 0 {
		return dsn[at+1:]
	}
	return dsn
}

// sqliteDBPath returns the path for the SQLite database file, always placed
// next to the executable so the location is predictable regardless of CWD.
func sqliteDBPath() string {
	exe, err := os.Executable()
	if err != nil {
		return "openagent.db"
	}
	return filepath.Join(filepath.Dir(exe), "openagent.db")
}

// mysqlProbeAddress is the endpoint probed to check whether the server behind
// the shipped default MySQL DSN is reachable. It is a variable so tests can
// simulate a MySQL outage without a real server.
var mysqlProbeAddress = "localhost:3306"

// isEmbeddedConf reports whether the binary runs from its embedded conf/app.conf.
// It is a variable so tests can cover the single-binary branch.
var isEmbeddedConf = embedsupport.IsEmbeddedConf

// resolveDatabase returns the effective driver and DSN to use.
// When the config holds the default unmodified MySQL values but no embedded
// conf is in use, the MySQL server configured by the operator must be reachable:
// an unreachable database is returned as an error so that startup fails instead
// of creating a fresh SQLite database that would re-seed the default admin.
// Single-binary (embedded conf) mode and an explicitly configured SQLite
// database keep using SQLite.
func resolveDatabase(driverName, dataSourceName string) (string, string, error) {
	dbName := conf.GetConfigString("dbName")

	if driverName != "mysql" || dataSourceName != defaultMySQLDataSourceName {
		fmt.Printf("OpenAgent: connecting to database [driver=%s, dsn=%s, db=%s]\n", driverName, maskDSN(dataSourceName), dbName)
		return driverName, dataSourceName, nil
	}

	// Single-binary mode: the embedded conf/app.conf was used because no
	// conf/app.conf file exists on disk. Always use SQLite in this case —
	// the default MySQL credentials are almost certainly wrong, and the user
	// has no obvious way to edit the config without creating the file manually.
	if isEmbeddedConf() {
		dsn := sqliteDBPath()
		fmt.Printf("OpenAgent: single-binary mode, using SQLite [dsn=%s]\n", dsn)
		return "sqlite3", dsn, nil
	}

	conn, err := net.DialTimeout("tcp", mysqlProbeAddress, 2*time.Second)
	if err != nil {
		return "", "", fmt.Errorf("the configured MySQL database at %s is unreachable: %v. Refusing to fall back to a new SQLite database; start MySQL, or set driverName = sqlite3 and dataSourceName explicitly to use SQLite", mysqlProbeAddress, err)
	}
	conn.Close()
	fmt.Printf("OpenAgent: connecting to database [driver=%s, dsn=%s, db=%s]\n", driverName, maskDSN(dataSourceName), dbName)
	return driverName, dataSourceName, nil
}

var (
	adapter                 *Adapter = nil
	providerAdapter         *Adapter = nil
	isCreateDatabaseDefined          = false
	createDatabase                   = true
)

func InitFlag() {
	if !isCreateDatabaseDefined {
		isCreateDatabaseDefined = true
		createDatabase = getCreateDatabaseFlag()
	}
}

func getCreateDatabaseFlag() bool {
	res := flag.Bool("createDatabase", false, "true if you need to create database")
	flag.Parse()
	return *res
}

func InitConfig() {
	err := beego.LoadAppConfig("ini", "../conf/app.conf")
	if err != nil {
		panic(err)
	}

	InitAdapter()
	CreateTables()
}

func InitAdapter() {
	driverName, dataSourceName, err := resolveDatabase(conf.GetConfigString("driverName"), conf.GetConfigDataSourceName())
	if err != nil {
		panic(err)
	}

	adapter = NewAdapter(driverName, dataSourceName)

	parentDbName := conf.GetConfigString("parentDbName")

	if adapter.DbName == parentDbName {
		parentDbName = ""
	}

	if parentDbName != "" {
		providerAdapter = NewAdapterWithDbName(driverName, dataSourceName, parentDbName)
	}
}

// RefreshProviderAdapter re-initializes providerAdapter based on the current
// parentDbName config (which may now come from the saved built-in site settings).
// It is safe to call at runtime after SyncSiteToConf updates the conf overrides.
func RefreshProviderAdapter() {
	parentDbName := conf.GetConfigString("parentDbName")

	if adapter != nil && adapter.DbName == parentDbName {
		parentDbName = ""
	}

	if parentDbName == "" {
		if providerAdapter != nil {
			providerAdapter.close()
			providerAdapter = nil
		}
		return
	}

	if providerAdapter != nil && providerAdapter.DbName == parentDbName {
		return
	}

	if providerAdapter != nil {
		providerAdapter.close()
	}
	providerAdapter = NewAdapterWithDbName(adapter.driverName, adapter.dataSourceName, parentDbName)
}

func CreateTables() {
	if createDatabase {
		err := adapter.CreateDatabase()
		if err != nil {
			panic(err)
		}
	}

	adapter.createTable()
}

// Adapter represents the MySQL adapter for policy storage.
type Adapter struct {
	driverName     string
	dataSourceName string
	DbName         string
	engine         *xorm.Engine
}

// finalizer is the destructor for Adapter.
func finalizer(a *Adapter) {
	if a.engine == nil {
		return
	}
	err := a.engine.Close()
	if err != nil {
		panic(err)
	}
}

// NewAdapter is the constructor for Adapter.
func NewAdapter(driverName string, dataSourceName string) *Adapter {
	a := &Adapter{}
	a.driverName = driverName
	a.dataSourceName = dataSourceName
	a.DbName = conf.GetConfigString("dbName")

	// Open the DB, create it if not existed.
	a.open()

	// Call the destructor when the object is released.
	runtime.SetFinalizer(a, finalizer)

	return a
}

func NewAdapterWithDbName(driverName string, dataSourceName string, dbName string) *Adapter {
	a := &Adapter{}
	a.driverName = driverName
	a.dataSourceName = dataSourceName
	a.DbName = dbName

	// Open the DB, create it if not existed.
	a.open()

	// Call the destructor when the object is released.
	runtime.SetFinalizer(a, finalizer)

	return a
}

func (a *Adapter) CreateDatabase() error {
	engine, err := xorm.NewEngine(a.driverName, a.dataSourceName)
	if err != nil {
		return err
	}
	defer engine.Close()

	var stmt string
	switch a.driverName {
	case "sqlite3", "sqlite":
		// SQLite creates the database file automatically on open; no DDL needed.
		return nil
	case "postgres":
		stmt = fmt.Sprintf(`
			DO $$
			BEGIN
				IF NOT EXISTS (SELECT FROM pg_database WHERE datname = '%s') THEN
					CREATE DATABASE %s WITH ENCODING='UTF8' LC_COLLATE='en_US.utf8' LC_CTYPE='en_US.utf8' TEMPLATE=template0;
				END IF;
			END
			$$`,
			a.DbName, a.DbName)
	default:
		stmt = fmt.Sprintf("CREATE DATABASE IF NOT EXISTS %s default charset utf8mb4 COLLATE utf8mb4_general_ci", a.DbName)
	}
	_, err = engine.Exec(stmt)
	if err != nil {
		return err
	}

	return nil
}

func (a *Adapter) open() {
	dataSourceName := a.dataSourceName + a.DbName
	if a.driverName == "mysql" {
		// MySQL DSN ends with "/" and the database name is appended separately.
	} else {
		// For SQLite, Postgres, MSSQL, etc. the full DSN is stored in dataSourceName.
		dataSourceName = a.dataSourceName
	}

	if a.driverName == "sqlite3" {
		// Append SQLite pragmas to avoid SQLITE_BUSY under concurrent requests:
		// WAL journal allows concurrent reads alongside a single writer;
		// busy_timeout makes SQLite retry for up to 5 s instead of returning BUSY immediately.
		sep := "?"
		if strings.Contains(dataSourceName, "?") {
			sep = "&"
		}
		dataSourceName += sep + "_journal_mode=WAL&_busy_timeout=5000"
	}

	engine, err := xorm.NewEngine(a.driverName, dataSourceName)
	if err != nil {
		panic(err)
	}

	if a.driverName == "sqlite3" {
		// SQLite supports only one writer at a time; a single connection avoids lock contention.
		engine.SetMaxOpenConns(1)
	}

	a.engine = engine
}

func (a *Adapter) close() {
	runtime.SetFinalizer(a, nil) // deregister before closing to prevent double-close
	a.engine.Close()
	a.engine = nil
}

func (a *Adapter) createTable() {
	err := a.engine.Sync2(new(Store))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(Provider))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(File))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(Vector))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(Chat))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(Message))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(Task))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(Scale))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(Form))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(Session))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(User))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(Record))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(Resource))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(Site))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(Skill))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(Tool))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(Snapshot))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(Server))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(Pipe))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(PipeRuntime))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(Comment))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(Experience))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(StoreVisit))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(Issue))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(StoreFavorite))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(Notification))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(ToolPolicy))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(Migration))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(Bounty))
	if err != nil {
		panic(err)
	}

	err = a.engine.Sync2(new(BountySetting))
	if err != nil {
		panic(err)
	}
}
