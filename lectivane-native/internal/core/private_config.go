package core

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
)

const (
	configRoot     = "/config"
	logoPackSHA256 = "ccdb245f530c270ac4aea7897924ff77908813831423e9b5598e1be324d5809f"
	sealedName     = "instance.bin"
	keyName        = ".lectivane-key"
	codeName       = "setup-code"
)

// The optional offline pack contains reviewed connector artwork only. It is
// public once served. Never read a config path supplied by an HTTP client.
func readConnectorLogos(dir string) (map[string][]byte, error) {
	const maxSize = 512 << 10
	p := filepath.Join(dir, "logos.json")
	info, err := os.Lstat(p)
	if os.IsNotExist(err) {
		return nil, nil
	}
	invalidPack := errors.New("invalid connector logos")
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxSize {
		return nil, invalidPack
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, invalidPack
	}
	defer f.Close()
	if actual, e := f.Stat(); e != nil || !os.SameFile(info, actual) {
		return nil, invalidPack
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	var logos map[string][]byte
	if err != nil || len(raw) > maxSize || digest(string(raw)) != logoPackSHA256 || json.Unmarshal(raw, &logos) != nil {
		return nil, invalidPack
	}
	return logos, nil
}

var errVolumePair = errors.New("configuration absente, invalide ou incompatible. Restaurez les volumes /config et /data de la même instance")

type privateSettings struct {
	Engine string
	// Only wizard credentials are stored. Never duplicate a value from the environment or a secret mount.
	URL           string `json:",omitempty"`
	GeneratedCode bool   `json:",omitempty"`
}

func privateFile(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil || !info.Mode().IsRegular() || !privateOwner(info) || (runtime.GOOS != "windows" && info.Mode().Perm() != 0600) {
		return nil, errVolumePair
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errVolumePair
	}
	defer f.Close()
	if actual, e := f.Stat(); e != nil || !os.SameFile(info, actual) {
		return nil, errVolumePair
	}
	raw, err := io.ReadAll(io.LimitReader(f, 16385))
	if err != nil || len(raw) == 0 || len(raw) > 16384 {
		return nil, errVolumePair
	}
	return raw, nil
}

// Publish a fully written file, without replacing an earlier installation.
func newPrivateFile(name string, data []byte) error {
	dir := filepath.Dir(name)
	f, err := os.CreateTemp(dir, ".lectivane-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Link(f.Name(), name)
}

func instanceCipher(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, errVolumePair
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errVolumePair
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func loadSettings(dir, data string) (*privateSettings, error) {
	key, err := privateFile(filepath.Join(data, keyName))
	if err != nil {
		return nil, err
	}
	sealed, err := privateFile(filepath.Join(dir, sealedName))
	if err != nil {
		return nil, err
	}
	if sealed == nil && key == nil {
		return nil, nil
	}
	c, err := instanceCipher(key)
	if err != nil || len(sealed) < c.Overhead() {
		return nil, errVolumePair
	}
	b, err := c.Open(nil, nil, sealed, []byte("Lectivane/v1"))
	var p privateSettings
	if err != nil || json.Unmarshal(b, &p) != nil || !among(p.Engine, "sqlite", "postgresql") || (p.Engine == "sqlite" && p.URL != "") {
		return nil, errVolumePair
	}
	return &p, nil
}

func saveSettings(dir, data string, p privateSettings) error {
	key := make([]byte, 32)
	rand.Read(key)
	c, err := instanceCipher(key)
	if err != nil {
		return err
	}
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	sealed := c.Seal(nil, nil, b, []byte("Lectivane/v1"))
	// A partial pair is never an empty installation. A clean failure of the
	// second write rolls back only the exact key just created here.
	keyPath := filepath.Join(data, keyName)
	if newPrivateFile(keyPath, key) != nil {
		return errors.New("écriture de la clé privée dans /data impossible")
	}
	if newPrivateFile(filepath.Join(dir, sealedName), sealed) != nil {
		if current, e := privateFile(keyPath); e == nil && equal(string(current), string(key)) {
			_ = os.Remove(keyPath)
		}
		return errors.New("écriture de la configuration privée dans /config impossible")
	}
	check, err := loadSettings(dir, data)
	if err != nil || check == nil || *check != p {
		return errVolumePair
	}
	return nil
}
