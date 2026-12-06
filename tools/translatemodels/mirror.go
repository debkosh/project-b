package main

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// record is one of Mozilla's: one file of one direction's models.
type record struct {
	Name       string `json:"name"`
	Version    string `json:"version"`
	FileType   string `json:"fileType"`
	Arch       string `json:"architecture"`
	From       string `json:"sourceLanguage"`
	To         string `json:"targetLanguage"`
	Filter     string `json:"filter_expression"`
	Unpacked   string `json:"decompressedHash"`
	UnpackedSz int64  `json:"decompressedSize"`
	Attachment struct {
		Hash     string `json:"hash"`
		Size     int64  `json:"size"`
		Location string `json:"location"`
	} `json:"attachment"`
}

// Catalog is catalog.json, as core/translate reads it.
type Catalog struct {
	Format     int                  `json:"format"`
	Published  time.Time            `json:"published"`
	Directions map[string]Direction `json:"directions"`
}

// Direction is one direction's models, from one language into another, "ja-en": one
// variant for every platform, or one for Android and one for the rest, as Mozilla has them.
type Direction struct {
	From     string    `json:"from"`
	To       string    `json:"to"`
	Variants []Variant `json:"variants"`
}

// Variant is one set of models: for "android", "desktop", or "" for both.
type Variant struct {
	Platform     string          `json:"platform"`
	Architecture string          `json:"architecture"`
	Version      string          `json:"version"`
	Files        map[string]File `json:"files"`
}

// File is one model file: the release's file of it, zstd, with its SHA-256 and size, and
// the name and SHA-256 and size of what it unpacks to.
type File struct {
	File         string `json:"file"`
	SHA256       string `json:"sha256"`
	Size         int64  `json:"size"`
	Name         string `json:"name"`
	UnpackedSHA  string `json:"unpacked_sha256"`
	UnpackedSize int64  `json:"unpacked_size"`
}

const (
	catalogName   = "catalog.json"
	signatureName = "catalog.json.sig"
)

var (
	// A language as Mozilla names it: "ja", "zh-Hans".
	langCode = regexp.MustCompile(`^[a-z]{2,3}(-[A-Z][a-z]{3})?$`)
	// A file's name inside a direction's folder.
	modelName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,120}$`)
	sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)
	// Mozilla's released versions; "3.0a1" and the like are Nightly's.
	released = regexp.MustCompile(`^[0-9]+(\.[0-9]+)*$`)
)

// platform is the platform a record's filter expression gives it, and false for one we
// don't take (Nightly's).
func platform(filter string) (string, bool) {
	switch strings.ReplaceAll(filter, " ", "") {
	case "":
		return "", true
	case "env.appinfo.OS=='Android'":
		return "android", true
	case "env.appinfo.OS!='Android'":
		return "desktop", true
	}
	return "", false
}

// newer says whether version a is after b, number by number.
func newer(a, b string) bool {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) || i < len(bs); i++ {
		var x, y int
		if i < len(as) {
			x, _ = strconv.Atoi(as[i])
		}
		if i < len(bs) {
			y, _ = strconv.Atoi(bs[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}

// pick builds the catalogue's directions from Mozilla's records, without the release file
// names: for each direction and platform, the newest released version whose files are all
// there (a model, a vocabulary or two, and a shortlist).
func pick(recs []record) (map[string]Direction, []string) {
	type key struct{ dir, platform, version, arch string }
	sets := map[key]map[string]record{}
	var skipped []string
	for _, r := range recs {
		p, ok := platform(r.Filter)
		if !ok || !released.MatchString(r.Version) {
			continue
		}
		if !langCode.MatchString(r.From) || !langCode.MatchString(r.To) || !modelName.MatchString(r.Name) ||
			!sha256Hex.MatchString(r.Attachment.Hash) || !sha256Hex.MatchString(r.Unpacked) {
			skipped = append(skipped, fmt.Sprintf("%s-%s %s: a field we can't take", r.From, r.To, r.Name))
			continue
		}
		k := key{r.From + "-" + r.To, p, r.Version, r.Arch}
		if sets[k] == nil {
			sets[k] = map[string]record{}
		}
		sets[k][r.FileType] = r
	}
	best := map[[2]string]key{}
	for k, files := range sets {
		if !complete(files) {
			skipped = append(skipped, fmt.Sprintf("%s %s %s: incomplete", k.dir, k.platform, k.version))
			continue
		}
		b, ok := best[[2]string{k.dir, k.platform}]
		if !ok || newer(k.version, b.version) || (k.version == b.version && k.arch < b.arch) {
			best[[2]string{k.dir, k.platform}] = k
		}
	}
	dirs := map[string]Direction{}
	for _, k := range best {
		files := sets[k]
		var any record
		v := Variant{Platform: k.platform, Architecture: k.arch, Version: k.version, Files: map[string]File{}}
		for t, r := range files {
			any = r
			v.Files[t] = File{SHA256: r.Attachment.Hash, Size: r.Attachment.Size, Name: r.Name,
				UnpackedSHA: r.Unpacked, UnpackedSize: r.UnpackedSz}
		}
		d := dirs[k.dir]
		d.From, d.To = any.From, any.To
		d.Variants = append(d.Variants, v)
		dirs[k.dir] = d
	}
	for k, d := range dirs {
		sort.Slice(d.Variants, func(i, j int) bool { return d.Variants[i].Platform < d.Variants[j].Platform })
		dirs[k] = d
	}
	sort.Strings(skipped)
	return dirs, skipped
}

// complete says whether a set has a model, a shortlist and its vocabularies.
func complete(f map[string]record) bool {
	_, model := f["model"]
	_, lex := f["lex"]
	_, vocab := f["vocab"]
	_, src := f["srcvocab"]
	_, trg := f["trgvocab"]
	return model && lex && (vocab || (src && trg))
}

// releaseName is a file's name on our release: its direction, its name, and the start of
// the hash of what it unpacks to, so a new version is a new name.
func releaseName(dir string, f File) string {
	return fmt.Sprintf("%s-%s-%s.zst", dir, f.Name, f.UnpackedSHA[:16])
}

type fetcher struct {
	client      *http.Client
	attachments string
}

func (f *fetcher) records(ctx context.Context, where string) ([]record, error) {
	var b []byte
	var err error
	if strings.HasPrefix(where, "https://") {
		b, err = f.get(ctx, where, 64<<20)
	} else {
		b, err = os.ReadFile(where)
	}
	if err != nil {
		return nil, fmt.Errorf("Mozilla's records: %v", err)
	}
	var r struct {
		Data []record `json:"data"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("Mozilla's records: %v", err)
	}
	if len(r.Data) == 0 {
		return nil, fmt.Errorf("Mozilla's records: none")
	}
	return r.Data, nil
}

func (f *fetcher) get(ctx context.Context, url string, limit int64) ([]byte, error) {
	var last error
	for try := 0; try < 3; try++ {
		req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "project-b-translatemodels/1")
		resp, err := f.client.Do(req)
		if err == nil {
			b, rerr := io.ReadAll(io.LimitReader(resp.Body, limit+1))
			resp.Body.Close()
			switch {
			case resp.StatusCode != 200:
				err = fmt.Errorf("%s: %s", url, resp.Status)
			case rerr != nil:
				err = rerr
			case int64(len(b)) > limit:
				err = fmt.Errorf("%s: over %d bytes", url, limit)
			default:
				return b, nil
			}
		}
		last = err
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Duration(try+1) * 5 * time.Second):
		}
	}
	return nil, last
}

// download is one record's file, checked against Mozilla's hash and size.
type downloader interface {
	download(ctx context.Context, r record) ([]byte, error)
}

func (f *fetcher) download(ctx context.Context, r record) ([]byte, error) {
	b, err := f.get(ctx, f.attachments+r.Attachment.Location, r.Attachment.Size)
	if err != nil {
		return nil, err
	}
	return b, nil
}

// mirror writes into out every file the release lacks, then the signed catalogue, and the
// names of every file the catalogue keeps into keep. It returns how many files are new.
func mirror(ctx context.Context, recs []record, d downloader, have map[string]bool, out, keep string,
	key ed25519.PrivateKey, now time.Time) (int, error) {
	dirs, skipped := pick(recs)
	for _, s := range skipped {
		fmt.Println("skipped:", s)
	}
	if len(dirs) == 0 {
		return 0, fmt.Errorf("no direction has all its files")
	}
	byHash := map[string]record{}
	for _, r := range recs {
		byHash[r.Attachment.Hash] = r
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return 0, err
	}
	names := []string{catalogName, signatureName}
	n := 0
	for dir, dd := range dirs {
		for vi, v := range dd.Variants {
			for t, f := range v.Files {
				f.File = releaseName(dir, f)
				v.Files[t] = f
				names = append(names, f.File)
				if have[f.File] {
					continue
				}
				b, err := d.download(ctx, byHash[f.SHA256])
				if err != nil {
					return n, err
				}
				sum := sha256.Sum256(b)
				if hex.EncodeToString(sum[:]) != f.SHA256 || int64(len(b)) != f.Size {
					return n, fmt.Errorf("%s: not the file Mozilla's record names", f.File)
				}
				if err := os.WriteFile(filepath.Join(out, f.File), b, 0o644); err != nil {
					return n, err
				}
				n++
			}
			dd.Variants[vi] = v
		}
		dirs[dir] = dd
	}
	cb, err := json.MarshalIndent(Catalog{Format: 1, Published: now.UTC().Truncate(time.Second), Directions: dirs}, "", " ")
	if err != nil {
		return n, err
	}
	if err := os.WriteFile(filepath.Join(out, catalogName), cb, 0o644); err != nil {
		return n, err
	}
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(key, cb)) + "\n"
	if err := os.WriteFile(filepath.Join(out, signatureName), []byte(sig), 0o644); err != nil {
		return n, err
	}
	if keep != "" {
		sort.Strings(names)
		if err := os.WriteFile(keep, []byte(strings.Join(names, "\n")+"\n"), 0o644); err != nil {
			return n, err
		}
	}
	return n, nil
}
