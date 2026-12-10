package keyring

import (
	"errors"
	"fmt"
	"testing"
	"time"

	gokeyring "github.com/zalando/go-keyring"
)

// The real Credential Manager, under a throwaway name (never the CLI's own
// entries): a key round-trips, Set replaces it, and a missing one is
// ErrNotFound.
func TestCredentialManager(t *testing.T) {
	const service = "Square Cloud CLI test"
	user := fmt.Sprint("t", time.Now().UnixNano())
	var s osStore
	cleanup(t, service, user)

	if _, err := s.Get(service, user); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get before Set = %v, want ErrNotFound", err)
	}
	for _, key := range []string{"key-1", "key-2"} {
		if err := s.Set(service, user, key); err != nil {
			t.Fatal(err)
		}
		if got, err := s.Get(service, user); err != nil || got != key {
			t.Fatalf("Get = %q, %v; want %q", got, err, key)
		}
	}
	if err := s.Delete(service, user); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(service, user); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second Delete = %v, want ErrNotFound", err)
	}
	if _, err := s.Get(service, user); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get after Delete = %v, want ErrNotFound", err)
	}
}

// The upgrade and the way back: a key go-keyring saved (every version before
// this package) reads back here, and one saved here reads back in go-keyring.
// Under a throwaway name too.
func TestSameEntriesAsGoKeyring(t *testing.T) {
	const service = "Square Cloud CLI test"
	user := fmt.Sprint("c", time.Now().UnixNano())
	var s osStore
	cleanup(t, service, user)

	if err := gokeyring.Set(service, user, "kéy-1"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Get(service, user); err != nil || got != "kéy-1" {
		t.Fatalf("Get of go-keyring's entry = %q, %v", got, err)
	}
	if err := s.Set(service, user, "kéy-2"); err != nil {
		t.Fatal(err)
	}
	if got, err := gokeyring.Get(service, user); err != nil || got != "kéy-2" {
		t.Fatalf("go-keyring's Get of our entry = %q, %v", got, err)
	}
	if err := s.Delete(service, user); err != nil {
		t.Fatal(err)
	}
	if _, err := gokeyring.Get(service, user); !errors.Is(err, gokeyring.ErrNotFound) {
		t.Fatalf("go-keyring's Get after our Delete = %v, want its ErrNotFound", err)
	}
}

// cleanup removes the test's entry when it ends, also through go-keyring: a
// broken Delete must not leave entries in the person's Credential Manager.
func cleanup(t *testing.T, service, user string) {
	t.Cleanup(func() {
		_ = osStore{}.Delete(service, user)
		_ = gokeyring.Delete(service, user)
	})
}
