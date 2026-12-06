//go:build !(darwin && cgo) && !(linux && !android)

package browserdata

// KeychainSecret needs macOS's keychain or Linux's Secret Service.
func KeychainSecret(string, string) ([]byte, error) { return nil, ErrNotOnThisSystem }

// KeychainItems needs macOS's keychain or Linux's Secret Service.
func KeychainItems() ([]KeychainItem, error) { return nil, ErrNotOnThisSystem }
