package mysqltest

import (
	"database/sql"
	_ "embed"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sqle "github.com/dolthub/go-mysql-server"
	"github.com/dolthub/go-mysql-server/memory"
	"github.com/dolthub/go-mysql-server/server"
	gmssql "github.com/dolthub/go-mysql-server/sql"
	_ "github.com/go-sql-driver/mysql"
)

const database = "music"

//go:embed schema.sql
var schema string

func Start(t *testing.T, seed string) (readerDSN string) {
	t.Helper()
	addr := freeAddr(t)
	reader := "root"
	if mysqld := os.Getenv("MYSQLD"); mysqld != "" {
		startMysqld(t, mysqld, addr)
		reader = "reader"
	} else {
		startInMemory(t, addr)
	}
	db, err := sql.Open("mysql", fmt.Sprintf("root@tcp(%s)/", addr))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	waitUntilUp(t, db)
	if reader != "root" {
		seed = "CREATE USER reader;\nGRANT SELECT ON " + database + ".* TO reader;\n" + seed
	}
	setup := "CREATE DATABASE IF NOT EXISTS " + database + ";\nUSE " + database + ";\n" + schema + seed
	for stmt := range strings.SplitSeq(setup, ";\n") {
		if strings.TrimSpace(stmt) == "" {
			continue
		}
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("%v in %s", err, stmt)
		}
	}
	return fmt.Sprintf("%s@tcp(%s)/%s", reader, addr, database)
}

func freeAddr(t *testing.T) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func waitUntilUp(t *testing.T, db *sql.DB) {
	deadline := time.Now().Add(30 * time.Second)
	for {
		err := db.Ping()
		if err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("test MySQL did not start: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func startInMemory(t *testing.T, addr string) {
	db := memory.NewDatabase(database)
	db.EnablePrimaryKeyIndexes()
	provider := memory.NewDBProvider(db)
	s, err := server.NewServer(
		server.Config{Protocol: "tcp", Address: addr},
		sqle.NewDefault(provider),
		gmssql.NewContext,
		memory.NewSessionBuilder(provider),
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	go s.Start()
	t.Cleanup(func() { s.Close() })
}

func startMysqld(t *testing.T, mysqld, addr string) {
	dir := t.TempDir()
	data := filepath.Join(dir, "data")
	if out, err := exec.Command(mysqld, "--no-defaults", "--initialize-insecure", "--datadir="+data).CombinedOutput(); err != nil {
		t.Fatalf("initialize mysqld: %v\n%s", err, out)
	}
	host, port, _ := net.SplitHostPort(addr)
	cmd := exec.Command(mysqld, "--no-defaults", "--datadir="+data, "--bind-address="+host, "--port="+port,
		"--mysqlx=0", "--default-time-zone=-05:00", "--socket=s")
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cmd.Process.Kill()
		cmd.Wait()
	})
}
