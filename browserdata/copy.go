package browserdata

import (
	"io"
	"os"
	"path/filepath"
)

// copied is a copy of the database at path, with its write-ahead log, as the browser may
// have it open; done removes it.
func copied(path string) (copyPath string, done func(), err error) {
	tmp, err := os.MkdirTemp("", "browserdata-")
	if err != nil {
		return "", nil, err
	}
	done = func() { os.RemoveAll(tmp) }
	copyPath = filepath.Join(tmp, filepath.Base(path))
	if err := copyFile(path, copyPath); err != nil {
		done()
		return "", nil, err
	}
	if err := copyFile(path+"-wal", copyPath+"-wal"); err != nil && !os.IsNotExist(err) {
		done()
		return "", nil, err
	}
	return copyPath, done, nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
