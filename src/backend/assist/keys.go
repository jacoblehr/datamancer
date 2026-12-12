package assist

import (
	"errors"
	"sync"

	"github.com/zalando/go-keyring"
)

// ErrNoKey means no key is stored for a provider kind.
var ErrNoKey = errors.New("no key stored")

// KeyStore keeps API keys. Implementations must never log or return a key
// anywhere except Get.
type KeyStore interface {
	Get(kind Kind) (string, error)
	Set(kind Kind, key string) error
	Delete(kind Kind) error
}

const keyringService = "refinery-assist"

// Keychain stores keys in the operating system's keychain (macOS Keychain,
// Windows Credential Manager, or a Secret Service such as GNOME Keyring on
// Linux). Where none is available, Set fails and the user can name an
// environment variable instead (Settings.KeyEnv).
type Keychain struct{}

func (Keychain) Get(kind Kind) (string, error) {
	key, err := keyring.Get(keyringService, string(kind))
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrNoKey
	}
	return key, err
}

func (Keychain) Set(kind Kind, key string) error {
	return keyring.Set(keyringService, string(kind), key)
}

func (Keychain) Delete(kind Kind) error {
	err := keyring.Delete(keyringService, string(kind))
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

// MemoryKeys is an in-process KeyStore for tests.
type MemoryKeys struct {
	mu   sync.Mutex
	keys map[Kind]string
}

func (m *MemoryKeys) Get(kind Kind) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if key, ok := m.keys[kind]; ok {
		return key, nil
	}
	return "", ErrNoKey
}

func (m *MemoryKeys) Set(kind Kind, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.keys == nil {
		m.keys = map[Kind]string{}
	}
	m.keys[kind] = key
	return nil
}

func (m *MemoryKeys) Delete(kind Kind) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.keys, kind)
	return nil
}
