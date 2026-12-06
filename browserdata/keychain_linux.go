//go:build linux && !android

package browserdata

import (
	"errors"
	"strings"

	"github.com/godbus/dbus/v5"
	ss "github.com/zalando/go-keyring/secret_service"
)

// A Chromium browser on Linux keeps its passwords' key in the desktop's Secret Service
// (GNOME Keyring, KeePassXC and others), in the default collection, as an item of this
// schema labelled "<name> Safe Storage", with the attribute application: "chrome",
// "chromium" or a fork's own (freedesktop_secret_key_provider.cc).
const chromiumSchema = "chrome_libsecret_os_crypt_password_v2"

const secrets = "org.freedesktop.secrets"

// safeStorageItems are the Secret Service's items of Chromium's schema, by their path,
// each with its label as the service and its application as the account.
func safeStorageItems() (*ss.SecretService, dbus.BusObject, map[dbus.ObjectPath]KeychainItem, error) {
	svc, err := ss.NewSecretService()
	if err != nil {
		return nil, nil, nil, err
	}
	collection := svc.GetLoginCollection()
	paths, err := svc.SearchItems(collection, map[string]string{"xdg:schema": chromiumSchema})
	if err != nil {
		return nil, nil, nil, err
	}
	items := map[dbus.ObjectPath]KeychainItem{}
	for _, p := range paths {
		item := svc.Object(secrets, p)
		label, err := item.GetProperty("org.freedesktop.Secret.Item.Label")
		if err != nil {
			continue
		}
		i := KeychainItem{}
		i.Service, _ = label.Value().(string)
		if attrs, err := item.GetProperty("org.freedesktop.Secret.Item.Attributes"); err == nil {
			if m, ok := attrs.Value().(map[string]string); ok {
				i.Account = m["application"]
			}
		}
		if strings.HasSuffix(i.Service, safeStorage) {
			items[p] = i
		}
	}
	return svc, collection, items, nil
}

// KeychainItems lists the Secret Service's "<name> Safe Storage" items. It reads their
// labels alone, so the desktop asks nothing.
func KeychainItems() ([]KeychainItem, error) {
	_, _, items, err := safeStorageItems()
	if err != nil {
		return nil, err
	}
	var out []KeychainItem
	for _, i := range items {
		out = append(out, i)
	}
	return out, nil
}

// KeychainSecret reads the secret of the item labelled service; account is the Mac's and
// isn't asked here, as a label names one item. A locked keyring is unlocked first, which
// the desktop asks the person about, and the call waits for as long as that question is up.
func KeychainSecret(service, _ string) ([]byte, error) {
	svc, collection, items, err := safeStorageItems()
	if err != nil {
		return nil, err
	}
	for path, i := range items {
		if i.Service != service {
			continue
		}
		if err := svc.Unlock(collection.Path()); err != nil {
			return nil, err
		}
		session, err := svc.OpenSession()
		if err != nil {
			return nil, err
		}
		defer svc.Close(session)
		secret, err := svc.GetSecret(path, session.Path())
		if err != nil {
			return nil, err
		}
		return secret.Value, nil
	}
	return nil, errors.New("browserdata: the Secret Service has no " + service)
}
