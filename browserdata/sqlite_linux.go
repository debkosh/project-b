//go:build linux && !android && cgo

package browserdata

import (
	"database/sql"

	_ "github.com/mattn/go-sqlite3"
)

// row is one row of a query's result.
type row struct{ v []any }

func (r row) text(i int) string {
	switch x := r.v[i].(type) {
	case string:
		return x
	case []byte:
		return string(x)
	}
	return ""
}

func (r row) int(i int) int64 {
	switch x := r.v[i].(type) {
	case int64:
		return x
	case float64:
		return int64(x)
	}
	return 0
}

func (r row) blob(i int) []byte {
	switch x := r.v[i].(type) {
	case []byte:
		return x
	case string:
		return []byte(x)
	}
	return nil
}

// query runs q on a copy of the database at path (copied), with the SQLite the app is
// built with, and calls each with every row. Linux has no SQLite of its own to count on.
func query(path, q string, each func(row)) error {
	copyPath, done, err := copied(path)
	if err != nil {
		return err
	}
	defer done()
	db, err := sql.Open("sqlite3", copyPath)
	if err != nil {
		return err
	}
	defer db.Close()
	rows, err := db.Query(q)
	if err != nil {
		return err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return err
	}
	for rows.Next() {
		v := make([]any, len(cols))
		to := make([]any, len(cols))
		for i := range v {
			to[i] = &v[i]
		}
		if err := rows.Scan(to...); err != nil {
			return err
		}
		each(row{v})
	}
	return rows.Err()
}
