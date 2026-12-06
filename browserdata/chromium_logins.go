package browserdata

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha1"
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"unicode/utf8"
)

// A Chromium browser on the Mac keeps saved passwords in its profile's Login Data (and,
// for those saved to the person's account, Login Data For Account), SQLite, each password
// "v10" then AES-128-CBC. The key is PBKDF2-SHA1 of a random secret the browser keeps in the
// login keychain as "<name> Safe Storage", with the salt "saltysalt", 1003 rounds; the IV
// is sixteen spaces. Firefox's own importer reads them so (ChromeMacOSLoginCrypto.sys.mjs).
//
// On Linux the same, with one round, and two keys: "v11" under a secret the desktop's
// Secret Service keeps, an item labelled "<name> Safe Storage" as on the Mac, and "v10"
// under the word "peanuts", which a browser uses when it finds no Secret Service
// (Chromium's components/os_crypt, freedesktop_secret_key_provider.cc and
// posix_key_provider.cc). A browser that keeps its key in KWallet is not read.

var chromiumLoginFiles = []string{"Login Data", "Login Data For Account"}

// A site's login: neither "never save" nor federated (signed in with another site), and
// a form's or a page's own (scheme 0 is a form; HTTP auth logins have a realm the store
// doesn't keep).
const chromiumLoginsWhere = `FROM logins WHERE blacklisted_by_user = 0 AND scheme = 0 AND (federation_url IS NULL OR federation_url = '')`

func chromiumCountLogins(dir string) (int, error) {
	n := 0
	for _, f := range chromiumLoginFiles {
		path := filepath.Join(dir, f)
		if !exists(path) {
			continue
		}
		if err := query(path, `SELECT COUNT(*) `+chromiumLoginsWhere, func(r row) { n += int(r.int(0)) }); err != nil {
			return n, err
		}
	}
	return n, nil
}

func chromiumLogins(dir string, k kind, keys Keys, goos string) ([]Login, error) {
	type sealed struct {
		origin, username  string
		password          []byte
		created, lastUsed int64
	}
	var rows []sealed
	for _, f := range chromiumLoginFiles {
		path := filepath.Join(dir, f)
		if !exists(path) {
			continue
		}
		err := query(path, `SELECT origin_url, username_value, password_value, date_created, date_last_used `+chromiumLoginsWhere, func(r row) {
			rows = append(rows, sealed{r.text(0), r.text(1), r.blob(2), r.int(3), r.int(4)})
		})
		if err != nil {
			return nil, err
		}
	}
	if len(rows) == 0 {
		return nil, nil
	}
	// The key for each tag the passwords begin with.
	byTag := map[string][]byte{}
	if goos == "linux" {
		byTag["v10"], _ = pbkdf2.Key(sha1.New, "peanuts", []byte("saltysalt"), 1, 16)
		if slices.ContainsFunc(rows, func(s sealed) bool { return bytes.HasPrefix(s.password, []byte("v11")) }) {
			key, err := chromiumKey(dir, k, keys, 1)
			if err != nil {
				return nil, err
			}
			byTag["v11"] = key
		}
	} else {
		key, err := chromiumKey(dir, k, keys, 1003)
		if err != nil {
			return nil, err
		}
		byTag["v10"] = key
	}
	var out []Login
	var bad int
	for _, s := range rows {
		password, err := chromiumDecrypt(byTag, s.password)
		if err != nil {
			bad++
			continue
		}
		out = append(out, Login{
			Origin: s.origin, Username: s.username, Password: password,
			Created: webkitTime(strconv.FormatInt(s.created, 10)), LastUsed: webkitTime(strconv.FormatInt(s.lastUsed, 10)),
		})
	}
	// A key that isn't this browser's opens none of them, or by chance one in a few hundred,
	// as nonsense; this browser's own opens all but any it sealed under a key it has since
	// lost. So when more fail than open, the key is the wrong one, and none is brought.
	if bad > len(out) {
		return nil, ErrWrongKey
	}
	return out, nil
}

// chromiumKey is the AES key, from keys.Item, or else the first of the browser's keychain
// names the keychain has: a known browser's own, or for one known by its folder alone the
// names its folders give, then Chromium's. rounds is PBKDF2's: 1003 on a Mac, 1 on Linux.
func chromiumKey(dir string, k kind, keys Keys, rounds int) ([]byte, error) {
	if keys.Secret == nil {
		return nil, ErrNoSecret
	}
	items := []KeychainItem{keys.Item}
	if keys.Item.Service == "" {
		items = nil
		names := k.keychain
		if k.id == OtherChromium {
			for _, f := range chromiumFolderNames(dir) {
				names = append(names, namesOf(f)...)
			}
		}
		if len(k.keychain) == 0 {
			names = append(names, "Chromium")
		}
		for _, name := range names {
			items = append(items, KeychainItem{Service: name + safeStorage, Account: name})
		}
	}
	for _, i := range items {
		secret, err := keys.Secret(i.Service, i.Account)
		if err != nil || len(secret) == 0 {
			continue
		}
		return pbkdf2.Key(sha1.New, string(secret), []byte("saltysalt"), rounds, 16)
	}
	return nil, ErrNoSecret
}

// chromiumDecrypt opens one password with the key for the tag it begins with, "v10" or
// "v11".
func chromiumDecrypt(byTag map[string][]byte, sealed []byte) (string, error) {
	if len(sealed) < 3 || byTag[string(sealed[:3])] == nil {
		return "", errors.New("browserdata: not a v10 or v11 password")
	}
	key, data := byTag[string(sealed[:3])], sealed[3:]
	if len(data) == 0 || len(data)%aes.BlockSize != 0 {
		return "", errors.New("browserdata: not a whole password")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	out := make([]byte, len(data))
	cipher.NewCBCDecrypter(block, bytes.Repeat([]byte(" "), aes.BlockSize)).CryptBlocks(out, data)
	out, err = unpad(out, aes.BlockSize)
	if err == nil && !utf8.Valid(out) {
		return "", errors.New("browserdata: not text: the key isn't this one")
	}
	return string(out), err
}

// unpad takes PKCS#7 padding off.
func unpad(b []byte, size int) ([]byte, error) {
	if len(b) == 0 {
		return nil, errors.New("browserdata: nothing to unpad")
	}
	n := int(b[len(b)-1])
	if n == 0 || n > size || n > len(b) || !bytes.Equal(b[len(b)-n:], bytes.Repeat([]byte{byte(n)}, n)) {
		return nil, errors.New("browserdata: bad padding: the key isn't this one")
	}
	return b[:len(b)-n], nil
}
