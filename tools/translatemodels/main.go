// Command translatemodels mirrors Firefox's translation models onto Project B's own GitHub
// release, as .github/workflows/translate-models.yml runs it each day (docs/translate.md,
// "Where the models come from"). It reads Mozilla's Remote Settings collection, picks each
// direction's current models, downloads into -out the files the release doesn't have yet
// (-have, one name a line), checking each against Mozilla's hash, and writes catalog.json,
// signed with the lists' key. -keep gets the name of every file the release keeps; the
// workflow deletes the rest. Files are Mozilla's own, zstd as published, named by the hash
// of what they unpack to, so a name never changes meaning.
//
//	LISTS_SIGNING_KEY=<base64 seed> go run . -out out -have have.txt -keep keep.txt
package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

// Mozilla's collection and where its files are.
const (
	recordsURL     = "https://firefox.settings.services.mozilla.com/v1/buckets/main/collections/translations-models-v2/records"
	attachmentsURL = "https://firefox-settings-attachments.cdn.mozilla.net/"
)

func main() {
	out := flag.String("out", "out", "where the new files and the signed catalogue go, for the upload")
	have := flag.String("have", "", "a file naming the release's files now, one a line")
	keep := flag.String("keep", "", "where the names of the files the release keeps go")
	records := flag.String("records", recordsURL, "Mozilla's records: their address or a saved copy")
	flag.Parse()
	log.SetFlags(0)

	key, err := signingKey(os.Getenv("LISTS_SIGNING_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	present := map[string]bool{}
	if *have != "" {
		b, err := os.ReadFile(*have)
		if err != nil {
			log.Fatal(err)
		}
		for _, l := range strings.Split(string(b), "\n") {
			if l = strings.TrimSpace(l); l != "" {
				present[l] = true
			}
		}
	}
	client := &http.Client{Timeout: 10 * time.Minute}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Hour)
	defer cancel()
	f := &fetcher{client: client, attachments: attachmentsURL}
	recs, err := f.records(ctx, *records)
	if err != nil {
		log.Fatal(err)
	}
	n, err := mirror(ctx, recs, f, present, *out, *keep, key, time.Now())
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("%d new files", n)
}

// signingKey is the private key from its 32-byte seed in base64 (the kosh's lists-signing.key).
func signingKey(s string) (ed25519.PrivateKey, error) {
	if s == "" {
		return nil, errors.New("LISTS_SIGNING_KEY is not set")
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New("LISTS_SIGNING_KEY is not a 32-byte seed in base64")
	}
	return ed25519.NewKeyFromSeed(seed), nil
}
