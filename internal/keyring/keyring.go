// Package keyring keeps API keys in the OS credential store, with
// go-keyring's API. On macOS and Linux it is go-keyring; on Windows it calls
// the Credential Manager itself (keyring_windows.go).
package keyring

import "errors"

// ErrNotFound is returned when the store has no secret for the user.
var ErrNotFound = errors.New("secret not found in keyring")

type store interface {
	Get(service, user string) (string, error)
	Set(service, user, secret string) error
	Delete(service, user string) error
}

var provider store = osStore{}

// Get returns the secret saved for user under service.
func Get(service, user string) (string, error) { return provider.Get(service, user) }

// Set saves secret for user under service, replacing any previous one.
func Set(service, user, secret string) error { return provider.Set(service, user, secret) }

// Delete removes the secret of user under service.
func Delete(service, user string) error { return provider.Delete(service, user) }

// MockInit swaps the OS store for an empty in-memory one, for tests.
func MockInit() { provider = mock{} }

// MockInitWithError makes every call fail with err, as with no store at all.
func MockInitWithError(err error) { provider = failing{err} }

type mock map[string]string

func (m mock) Get(service, user string) (string, error) {
	if s, ok := m[service+":"+user]; ok {
		return s, nil
	}
	return "", ErrNotFound
}

func (m mock) Set(service, user, secret string) error {
	m[service+":"+user] = secret
	return nil
}

func (m mock) Delete(service, user string) error {
	if _, ok := m[service+":"+user]; !ok {
		return ErrNotFound
	}
	delete(m, service+":"+user)
	return nil
}

type failing struct{ err error }

func (f failing) Get(string, string) (string, error) { return "", f.err }
func (f failing) Set(string, string, string) error   { return f.err }
func (f failing) Delete(string, string) error        { return f.err }
