//go:build !(darwin && cgo) && !(linux && !android && cgo)

package browserdata

type row struct{}

func (row) text(int) string { return "" }
func (row) int(int) int64   { return 0 }
func (row) blob(int) []byte { return nil }

// query needs the Mac's SQLite or the app's own on Linux.
func query(string, string, func(row)) error { return ErrNotOnThisSystem }
