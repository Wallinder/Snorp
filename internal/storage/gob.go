package storage

import (
	"encoding/gob"
	"os"
	"path/filepath"
)

func init() {
	// JSON decoded into interface fields (e.g. User.Collectibles).
	gob.Register(map[string]any{})
	gob.Register([]any{})
}

func saveGob(path string, object any) error {
	// Only replace a good record once the new one is fully encoded and closed.
	file, err := os.CreateTemp(filepath.Dir(path), ".snorp-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())

	if err := gob.NewEncoder(file).Encode(object); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path+".gob")
}

func readGob(path string, object any) error {
	file, err := os.Open(path + ".gob")
	if err != nil {
		return err
	}
	defer file.Close()

	return gob.NewDecoder(file).Decode(object)
}
