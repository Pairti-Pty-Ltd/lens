//go:build js && wasm

package main

import (
	"encoding/json"
	"fmt"
	"pairti-lense/internal/doc"
	"syscall/js"
)

func tableStorageKey(key string) string {
	return "lens.table-views." + js.Global().Get("location").Get("pathname").String() + "\x00" + key
}
func readTablePresets(key string) (out map[string]doc.TableView, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("reading saved views: %v", r)
		}
	}()
	out = map[string]doc.TableView{}
	v := js.Global().Get("localStorage").Call("getItem", tableStorageKey(key))
	if v.Type() == js.TypeString {
		err = json.Unmarshal([]byte(v.String()), &out)
	}
	return
}
func writeTablePreset(key, name string, view doc.TableView) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("saving table view: %v", r)
		}
	}()
	views, err := readTablePresets(key)
	if err != nil {
		return err
	}
	views[name] = view
	b, err := json.Marshal(views)
	if err != nil {
		return err
	}
	js.Global().Get("localStorage").Call("setItem", tableStorageKey(key), string(b))
	return nil
}
func saveTableCopy(_, name, text string) error {
	name, err := tableCopyName(name)
	if err != nil {
		return err
	}
	js.Global().Call("download", name, text)
	return nil
}
