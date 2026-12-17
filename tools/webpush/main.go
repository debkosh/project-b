// Command webpush sends a push as a site's server does, for tools/check_push.py: the message
// sealed for the browser (RFC 8291) and signed with the site's key (RFC 8292).
//
//	webpush key                                     # a new key of a site's: private, public
//	webpush send <private> <endpoint> <p256dh> <auth> <text>   # prints the service's status
//
// Keys and secrets are base64url, as pages have them.
package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"time"
)

var b64 = base64.RawURLEncoding

func must[T any](v T, err error) T {
	if err != nil {
		log.Fatal(err)
	}
	return v
}

func main() {
	log.SetFlags(0)
	switch {
	case len(os.Args) == 2 && os.Args[1] == "key":
		k := must(ecdh.P256().GenerateKey(rand.Reader))
		fmt.Println(b64.EncodeToString(k.Bytes()), b64.EncodeToString(k.PublicKey().Bytes()))
	case len(os.Args) == 7 && os.Args[1] == "send":
		send(os.Args[2], os.Args[3], os.Args[4], os.Args[5], os.Args[6])
	default:
		log.Fatal("webpush key | webpush send <private> <endpoint> <p256dh> <auth> <text>")
	}
}

func send(private, endpoint, p256dh, auth, text string) {
	req := must(http.NewRequest("POST", endpoint, bytes.NewReader(seal(must(b64.DecodeString(p256dh)), must(b64.DecodeString(auth)), []byte(text)))))
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", "300")
	req.Header.Set("Urgency", "high")
	req.Header.Set("Authorization", signed(must(b64.DecodeString(private)), endpoint))
	resp := must((&http.Client{Timeout: 30 * time.Second}).Do(req))
	defer resp.Body.Close()
	said, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
	fmt.Println(resp.StatusCode, string(bytes.ReplaceAll(said, []byte("\n"), []byte(" "))))
}

// seal is text for the browser whose key and secret are given, in one record.
func seal(browser, auth, text []byte) []byte {
	own := must(ecdh.P256().GenerateKey(rand.Reader))
	shared := must(own.ECDH(must(ecdh.P256().NewPublicKey(browser))))
	pub := own.PublicKey().Bytes()
	ikm := must(hkdf.Key(sha256.New, shared, auth, "WebPush: info\x00"+string(browser)+string(pub), 32))
	salt := make([]byte, 16)
	rand.Read(salt)
	key := must(hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16))
	nonce := must(hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12))
	head := binary.BigEndian.AppendUint32(salt, 4096)
	head = append(append(head, byte(len(pub))), pub...)
	gcm := must(cipher.NewGCM(must(aes.NewCipher(key))))
	return gcm.Seal(head, nonce, append(text[:len(text):len(text)], 2), nil)
}

// signed is the Authorization that says the site whose key is private sends to endpoint.
func signed(private []byte, endpoint string) string {
	k := must(ecdsa.ParseRawPrivateKey(elliptic.P256(), private))
	to := must(url.Parse(endpoint))
	claims := fmt.Sprintf(`{"aud":"%s://%s","exp":%d,"sub":"mailto:test@example.com"}`, to.Scheme, to.Host, time.Now().Add(time.Hour).Unix())
	token := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + b64.EncodeToString([]byte(claims))
	sum := sha256.Sum256([]byte(token))
	r, s, err := ecdsa.Sign(rand.Reader, k, sum[:])
	if err != nil {
		log.Fatal(err)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return "vapid t=" + token + "." + b64.EncodeToString(sig) + ", k=" + b64.EncodeToString(must(k.PublicKey.Bytes()))
}
