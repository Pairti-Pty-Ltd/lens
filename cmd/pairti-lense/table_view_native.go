//go:build !js

package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"pairti-lense/internal/doc"
	"path/filepath"
)

type namedTableView struct {
	Name string
	View doc.TableView
}

func presetDir(key string) (string, error) {
	base, err := os.UserConfigDir()
	return filepath.Join(base, "pairti-lense", "table-views", fmt.Sprintf("%x", sha256.Sum256([]byte(key)))), err
}
func readTablePresets(key string) (map[string]doc.TableView, error) {
	result := map[string]doc.TableView{}
	dir, err := presetDir(key)
	if err != nil {
		return nil, err
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	for _, path := range files {
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var v namedTableView
		if err = json.Unmarshal(b, &v); err != nil {
			return nil, err
		}
		result[v.Name] = v.View
	}
	return result, nil
}
func writeTablePreset(key, name string, view doc.TableView) error {
	dir, err := presetDir(key)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	b, err := json.Marshal(namedTableView{name, view})
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".view-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	err = errors.Join(err, f.Close())
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, fmt.Sprintf("%x.json", sha256.Sum256([]byte(name)))))
}
func saveTableCopy(source, name, text string) error {
	name, err := tableCopyName(name)
	if err != nil {
		return err
	}
	path := filepath.Join(filepath.Dir(source), name)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	err = errors.Join(err, f.Close())
	if err != nil {
		os.Remove(path)
	}
	return err
}
