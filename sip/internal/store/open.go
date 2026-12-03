package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"sip/internal/model"

	_ "modernc.org/sqlite"
)

// Store 持有单写连接与读连接池（技术方案 §3.3-3）。
type Store struct {
	Path  string
	write *sql.DB
	read  *sql.DB
}

// Open 打开 SQLite（WAL），执行迁移并标记遗留 running 记录。
func Open(path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, &model.CollectError{Code: model.CodeDirPermission, Detail: err.Error(), Err: err}
		}
	}
	dsn := "file:" + filepath.ToSlash(path) + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
	write, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, wrapStoreErr(err)
	}
	write.SetMaxOpenConns(1)
	read, err := sql.Open("sqlite", dsn)
	if err != nil {
		_ = write.Close()
		return nil, wrapStoreErr(err)
	}
	read.SetMaxOpenConns(4)

	if err := write.Ping(); err != nil {
		_ = write.Close()
		_ = read.Close()
		return nil, wrapStoreErr(err)
	}
	s := &Store{Path: path, write: write, read: read}
	if err := s.migrate(); err != nil {
		_ = s.Close()
		return nil, err
	}
	return s, nil
}

// Close 关闭连接。
func (s *Store) Close() error {
	var first error
	if s.read != nil {
		first = s.read.Close()
	}
	if s.write != nil {
		if err := s.write.Close(); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// Ping 用于 /readyz。
func (s *Store) Ping() error { return s.read.Ping() }

func wrapStoreErr(err error) error {
	if err == nil {
		return nil
	}
	code := model.CodeStoreWrite
	if strings.Contains(strings.ToLower(err.Error()), "database is locked") || strings.Contains(strings.ToLower(err.Error()), "busy") {
		code = model.CodeStoreBusy
	}
	return fmt.Errorf("%s: %w", code, err)
}
