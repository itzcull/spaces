package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"
)

func sortedKeys[K ~int | ~string, T any](m map[K]T) []K { return slices.Sorted(maps.Keys(m)) }

// encoding/json accepts duplicate keys and silently converts null into zero values.
func scanValue(d *json.Decoder, field string, typ reflect.Type, depth int) error {
	if depth > 32 {
		return fmt.Errorf("JSON nesting exceeds schema depth")
	}
	token, err := d.Token()
	settings := typ == reflect.TypeFor[environment]()
	if settings && (err != nil || token != json.Delim('{')) {
		return fmt.Errorf("%s: expected an object of environment variables", field)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", field, err)
	}
	switch token {
	case nil:
		return fmt.Errorf("%s: null is not allowed", field)
	case json.Delim('{'), json.Delim('['):
		seen := map[string]bool{}
		for i := 0; d.More(); i++ {
			key := fmt.Sprint(i)
			if token == json.Delim('{') {
				t, e := d.Token()
				if e != nil {
					return e
				}
				key = t.(string)
				if seen[key] {
					return fmt.Errorf("%s: duplicate key %q", field, key)
				}
				seen[key] = true
			}
			// Descending into a malformed setting could expose its contents in an error path.
			if settings {
				value, err := d.Token()
				if _, ok := value.(string); err != nil || !ok {
					return fmt.Errorf("%s.%q: expected a string", field, key)
				}
				continue
			}
			var child reflect.Type
			if typ != nil && typ != reflect.TypeFor[json.RawMessage]() {
				if typ.Kind() == reflect.Pointer {
					typ = typ.Elem()
				}
				switch typ.Kind() {
				case reflect.Map, reflect.Slice:
					child = typ.Elem()
				case reflect.Struct:
					for j := 0; j < typ.NumField(); j++ {
						f := typ.Field(j)
						tag, _, _ := strings.Cut(f.Tag.Get("json"), ",")
						if tag == key {
							child = f.Type
							break
						}
					}
					if child == nil {
						return fmt.Errorf("%s: unknown field %q", field, key)
					}
				}
			}
			if err := scanValue(d, field+"."+key, child, depth+1); err != nil {
				return err
			}
		}
		_, err = d.Token()
	}
	return err
}

func (o execution) getProperty() (bool, error) {
	keys := strings.Split(o.Argument, ".")
	if slices.Contains(keys, "") {
		return false, SelectorError("expected a nonempty dot-separated property path")
	}
	m, err := o.selectManifest(o.Path)
	if err != nil {
		return false, err
	}
	o.out.Source, o.out.Root = m.Source, filepath.Dir(m.Source)
	value, found, err := m.property(keys)
	if err != nil {
		return false, err
	}
	if !found {
		o.emit(MissingProperty{Property: o.Argument})
		return true, nil
	}
	o.data(value)
	return false, nil
}

func (m manifest) property(keys []string) (string, bool, error) {
	// Query the validated bytes, not the expanded config. An empty string
	// can disappear on re-encoding, and imported definitions are not local.
	var value any
	if err := json.Unmarshal(m.declaration, &value); err != nil {
		return "", false, err
	}
	for _, key := range keys {
		object, ok := value.(map[string]any)
		if !ok {
			return "", false, fmt.Errorf("property %q: expected an object before %q", strings.Join(keys, "."), key)
		}
		value, ok = object[key]
		if !ok {
			return "", false, nil
		}
	}
	text, ok := value.(string)
	if !ok {
		return "", false, fmt.Errorf("property %q is not a string", strings.Join(keys, "."))
	}
	return text, true, nil
}

func decode(data []byte, v any) error {
	if !utf8.Valid(data) {
		return fmt.Errorf("invalid UTF-8")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	if err := scanValue(d, "$", reflect.TypeOf(v).Elem(), 0); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("trailing JSON data")
	}
	d = json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	return d.Decode(v)
}
