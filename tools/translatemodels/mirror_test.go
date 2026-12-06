package main

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeFiles map[string][]byte // by Mozilla's hash

func (f fakeFiles) download(_ context.Context, r record) ([]byte, error) {
	b, ok := f[r.Attachment.Hash]
	if !ok {
		return nil, fmt.Errorf("no file %s", r.Name)
	}
	return b, nil
}

func hexSum(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

// rec makes a record whose file is content, and adds the file to files.
func rec(files fakeFiles, from, to, typ, name, version, arch, filter, content string) record {
	var r record
	r.From, r.To, r.FileType, r.Name, r.Version, r.Arch, r.Filter = from, to, typ, name, version, arch, filter
	b := []byte("zst:" + content)
	r.Attachment.Hash, r.Attachment.Size, r.Attachment.Location = hexSum(b), int64(len(b)), "x/"+name
	r.Unpacked, r.UnpackedSz = hexSum([]byte(content)), int64(len(content))
	files[r.Attachment.Hash] = b
	return r
}

func set(files fakeFiles, from, to, version, arch, filter, tag string) []record {
	p := from + to
	return []record{
		rec(files, from, to, "model", "model."+p+".intgemm.alphas.bin", version, arch, filter, tag+"m"),
		rec(files, from, to, "lex", "lex.50.50."+p+".s2t.bin", version, arch, filter, tag+"l"),
		rec(files, from, to, "vocab", "vocab."+p+".spm", version, arch, filter, tag+"v"),
	}
}

// The mirror takes each direction's newest released models, one set for every platform or
// one for Android and one for the rest, skips Nightly's and incomplete sets, downloads only
// what the release lacks, checks each file against Mozilla's hash, and signs the catalogue.
func TestTheMirrorPicksChecksAndSigns(t *testing.T) {
	files := fakeFiles{}
	var recs []record
	recs = append(recs, set(files, "id", "en", "3.0", "tiny", "", "id-old")...)
	recs = append(recs, set(files, "id", "en", "3.1", "tiny", "", "id-new")...)
	recs = append(recs, set(files, "id", "en", "3.2a1", "tiny", "env.channel == 'default' || env.channel == 'nightly'", "id-nightly")...)
	recs = append(recs, set(files, "zh-Hans", "en", "3.0", "base", "env.appinfo.OS != 'Android'", "zh-desk")...)
	recs = append(recs, set(files, "zh-Hans", "en", "3.1", "base-memory", "env.appinfo.OS == 'Android'", "zh-and")...)
	// A set without its shortlist.
	recs = append(recs, set(files, "en", "xx", "3.0", "tiny", "", "xx")[:1]...)

	pub, key, _ := ed25519.GenerateKey(nil)
	out := t.TempDir()
	keep := filepath.Join(t.TempDir(), "keep.txt")
	have := map[string]bool{}
	idModel := recs[3]
	have[releaseName("id-en", File{Name: idModel.Name, UnpackedSHA: idModel.Unpacked})] = true

	n, err := mirror(context.Background(), recs, files, have, out, keep, key, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if n != 8 {
		t.Fatalf("%d new files, want 8: the 3.1 Indonesian set less its model the release has, and both Chinese sets", n)
	}
	cb, _ := os.ReadFile(filepath.Join(out, catalogName))
	sig, _ := os.ReadFile(filepath.Join(out, signatureName))
	raw, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
	if !ed25519.Verify(pub, cb, raw) {
		t.Fatal("the catalogue's signature doesn't verify")
	}
	var c Catalog
	if err := json.Unmarshal(cb, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Directions) != 2 {
		t.Fatalf("directions %v, want id-en and zh-Hans-en", c.Directions)
	}
	id := c.Directions["id-en"]
	if len(id.Variants) != 1 || id.Variants[0].Version != "3.1" || id.Variants[0].Platform != "" {
		t.Fatalf("id-en: %+v, want 3.1 for every platform", id.Variants)
	}
	zh := c.Directions["zh-Hans-en"]
	if zh.From != "zh-Hans" || len(zh.Variants) != 2 || zh.Variants[0].Platform != "android" || zh.Variants[1].Platform != "desktop" {
		t.Fatalf("zh-Hans-en: %+v, want an Android set and a desktop one", zh)
	}
	for _, v := range append(id.Variants, zh.Variants...) {
		for _, f := range v.Files {
			b, err := os.ReadFile(filepath.Join(out, f.File))
			if err != nil {
				if have[f.File] {
					continue
				}
				t.Fatalf("%s isn't in out", f.File)
			}
			if hexSum(b) != f.SHA256 {
				t.Fatalf("%s: its hash isn't the catalogue's", f.File)
			}
		}
	}
	k, _ := os.ReadFile(keep)
	if got := strings.Count(string(k), "\n"); got != 2+9 {
		t.Fatalf("keep names %d files, want the catalogue, its signature and 9 model files:\n%s", got, k)
	}

	// A file that isn't the one Mozilla's record names stops the run.
	for h := range files {
		files[h] = []byte("tampered")
	}
	if _, err := mirror(context.Background(), recs, files, nil, t.TempDir(), "", key, time.Unix(0, 0)); err == nil {
		t.Fatal("a file that doesn't match Mozilla's hash was taken")
	}
}
