package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/squarecloudofc/cli/internal/keyring"
)

// DefaultProfile is the login used without --profile or SQUARECLOUD_PROFILE.
const DefaultProfile = "default"

var profileName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,31}$`)

// ErrInvalidProfile is returned by Load for a profile name that is not 1-32
// letters, digits, - or _.
var ErrInvalidProfile = errors.New("invalid profile name")

// Load reads the saved config of a profile ("" is DefaultProfile): config.json
// for the default one, profiles/<name>.json for the others. The API key is
// read from the keychain on first use (Key). The language is not part of it:
// the CLI detects it on every run (i18n.DetectSystemLanguage), and a "locale"
// left by older versions is ignored and dropped on the next Save.
func Load(profile string) (*Config, error) {
	if profile == "" {
		profile = DefaultProfile
	}
	if !profileName.MatchString(profile) {
		return nil, ErrInvalidProfile
	}

	dir := ConfigDir()
	if dir == "" {
		return &Config{profile: profile}, nil // Save reports ErrNoConfigDir
	}

	configPath := filepath.Join(dir, ConfigFileName)
	if profile != DefaultProfile {
		configPath = filepath.Join(dir, "profiles", profile+".json")
	}
	configFile := New(configPath)
	configFile.profile = profile

	file, err := os.Open(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return configFile, nil
		}

		return nil, err
	}
	defer file.Close()

	return configFile, configFile.LoadFromReader(file)
}

// KeychainProfiles lists the profiles whose API key is in the keychain: the
// default one and each profiles/<name>.json.
func KeychainProfiles() []string {
	profiles := []string{DefaultProfile}
	if dir := ConfigDir(); dir != "" {
		files, _ := filepath.Glob(filepath.Join(dir, "profiles", "*.json"))
		for _, f := range files {
			if name := strings.TrimSuffix(filepath.Base(f), ".json"); name != DefaultProfile && profileName.MatchString(name) {
				profiles = append(profiles, name)
			}
		}
	}

	var saved []string
	for _, p := range profiles {
		if key, err := keyring.Get(KeychainService, p); err == nil && key != "" {
			saved = append(saved, p)
		}
	}
	return saved
}

// DeleteKey removes the API key of profile from the keychain; nil when it
// was not there.
func DeleteKey(profile string) error {
	if err := keyring.Delete(KeychainService, profile); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	return nil
}

// RemoveDir deletes the config folder (ConfigDir) with everything in it:
// every profile, keys saved in the file, the update check cache. It refuses
// an empty, relative or root path, which only a broken HOME, APPDATA or
// XDG_CONFIG_HOME gives.
func RemoveDir() error {
	dir := ConfigDir()
	if dir == "" || !filepath.IsAbs(dir) || filepath.Dir(dir) == dir {
		return fmt.Errorf("refusing to delete %q as the config folder", dir)
	}
	return os.RemoveAll(dir)
}
