package translate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/klauspost/compress/zstd"
)

// Store keeps the models on disk, in Dir: a folder per direction, "ja-en", and in it a
// folder per variant (Variant.Key) with the unpacked files and readyName, written last,
// once every file has checked. A folder without it is a download that didn't finish.
type Store struct {
	Dir     string
	BaseURL string
	Client  *http.Client
}

// readyName marks a variant's folder complete; it holds the variant, as JSON.
const readyName = "ready.json"

// Installed is the folder of the direction's variant that is complete on disk, and that
// variant; false for none.
func (s *Store) Installed(dir string) (string, Variant, bool) {
	entries, _ := os.ReadDir(filepath.Join(s.Dir, dir))
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		folder := filepath.Join(s.Dir, dir, e.Name())
		b, err := os.ReadFile(filepath.Join(folder, readyName))
		if err != nil {
			continue
		}
		var v Variant
		if json.Unmarshal(b, &v) == nil && v.Key() == e.Name() {
			return folder, v, true
		}
	}
	return "", Variant{}, false
}

// Size is the bytes a direction's files take on disk.
func (s *Store) Size(dir string) int64 {
	var n int64
	filepath.WalkDir(filepath.Join(s.Dir, dir), func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if fi, err := d.Info(); err == nil {
				n += fi.Size()
			}
		}
		return nil
	})
	return n
}

// Remove deletes a direction's files.
func (s *Store) Remove(dir string) error {
	if _, _, ok := SplitDirection(dir); !ok {
		return fmt.Errorf("no direction %q", dir)
	}
	return os.RemoveAll(filepath.Join(s.Dir, dir))
}

// Download fetches a direction's variant into its folder, checking each file's hash
// packed and unpacked, and reports the bytes fetched so far to progress. Only once every
// file checked is it marked ready, and the direction's other variants deleted.
func (s *Store) Download(ctx context.Context, dir string, v Variant, progress func(int64)) error {
	if _, _, ok := SplitDirection(dir); !ok {
		return fmt.Errorf("no direction %q", dir)
	}
	final := filepath.Join(s.Dir, dir, v.Key())
	tmp := filepath.Join(s.Dir, dir, "."+v.Key()+".part")
	os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return err
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(tmp)
		}
	}()
	var done int64
	for _, f := range v.Files {
		if err := s.fetch(ctx, f, filepath.Join(tmp, f.Name), func(n int64) {
			if progress != nil {
				progress(done + n)
			}
		}); err != nil {
			return err
		}
		done += f.Size
	}
	b, _ := json.Marshal(v)
	if err := os.WriteFile(filepath.Join(tmp, readyName), b, 0o600); err != nil {
		return err
	}
	os.RemoveAll(final)
	if err := os.Rename(tmp, final); err != nil {
		return err
	}
	ok = true
	entries, _ := os.ReadDir(filepath.Join(s.Dir, dir))
	for _, e := range entries {
		if e.Name() != v.Key() && !strings.HasSuffix(e.Name(), ".part") {
			os.RemoveAll(filepath.Join(s.Dir, dir, e.Name()))
		}
	}
	return nil
}

// fetch downloads one file, unpacking it as it comes, into path.
func (s *Store) fetch(ctx context.Context, f File, path string, progress func(int64)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.BaseURL+f.File, nil)
	if err != nil {
		return err
	}
	resp, err := s.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", f.File, resp.Status)
	}
	packed := sha256.New()
	counted := &counter{r: io.LimitReader(resp.Body, f.Size+1), h: packed, report: progress}
	d, err := zstd.NewReader(counted, zstd.WithDecoderConcurrency(1), zstd.WithDecoderLowmem(true))
	if err != nil {
		return err
	}
	defer d.Close()
	out, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	unpacked := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, unpacked), io.LimitReader(d, f.UnpackedSize+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("%s: %v", f.File, err)
	}
	// Whatever is left of the download counts toward its hash too.
	io.Copy(io.Discard, counted)
	switch {
	case counted.n != f.Size || hex.EncodeToString(packed.Sum(nil)) != f.SHA256:
		return fmt.Errorf("%s isn't the file the catalogue names", f.File)
	case n != f.UnpackedSize || hex.EncodeToString(unpacked.Sum(nil)) != f.UnpackedSHA:
		return fmt.Errorf("%s doesn't unpack to the file the catalogue names", f.File)
	}
	return nil
}

type counter struct {
	r      io.Reader
	h      hash.Hash
	n      int64
	report func(int64)
}

func (c *counter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.h.Write(p[:n])
	c.n += int64(n)
	if n > 0 && c.report != nil {
		c.report(c.n)
	}
	return n, err
}

// ErrNotDownloaded is a translation's answer when a direction it needs isn't on disk.
var ErrNotDownloaded = errors.New("the language isn't downloaded")
