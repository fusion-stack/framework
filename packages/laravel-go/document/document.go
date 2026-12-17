// Package document reads and rewrites JSON documents without losing the order of their keys, and
// has the helpers version changes use to rewrite JSON:API documents and plain JSON.
//
// [Decode] returns a value made of *[Object] for objects, []any for arrays, string, bool, nil,
// and [jsontext.Value] for numbers, which keeps each number exactly as it was written. Any other
// Go value may be put into a document, and [Encode] marshals it with encoding/json/v2.
package document

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"slices"
	"strings"
)

// Member is one key of an [Object] and its value.
type Member struct {
	Name  string
	Value any
}

// Object is a JSON object that keeps its keys in order.
type Object struct {
	Members []Member
}

// NewObject returns an object with the members given as name, value pairs.
func NewObject(pairs ...any) *Object {
	object := &Object{}
	for i := 0; i+1 < len(pairs); i += 2 {
		name, _ := pairs[i].(string)
		object.Set(name, pairs[i+1])
	}

	return object
}

// Len returns the number of members.
func (o *Object) Len() int {
	if o == nil {
		return 0
	}

	return len(o.Members)
}

func (o *Object) index(name string) int {
	if o == nil {
		return -1
	}

	return slices.IndexFunc(o.Members, func(member Member) bool { return member.Name == name })
}

// Get returns the value of name, and whether the object has it.
func (o *Object) Get(name string) (any, bool) {
	if i := o.index(name); i >= 0 {
		return o.Members[i].Value, true
	}

	return nil, false
}

// Has reports whether the object has name.
func (o *Object) Has(name string) bool {
	return o.index(name) >= 0
}

// Set replaces the value of name in place, or appends name when the object does not have it.
func (o *Object) Set(name string, value any) {
	if i := o.index(name); i >= 0 {
		o.Members[i].Value = value

		return
	}
	o.Members = append(o.Members, Member{Name: name, Value: value})
}

// Delete removes name.
func (o *Object) Delete(name string) {
	if i := o.index(name); i >= 0 {
		o.Members = slices.Delete(o.Members, i, i+1)
	}
}

// Rename renames the key from to to in place, keeping the order of the keys. A key already named
// to is removed. Nothing changes when the object does not have from.
func (o *Object) Rename(from, to string) {
	i := o.index(from)
	if i < 0 || from == to {
		return
	}
	if j := o.index(to); j >= 0 {
		o.Members = slices.Delete(o.Members, j, j+1)
		if j < i {
			i--
		}
	}
	o.Members[i].Name = to
}

// MarshalJSONTo writes the object with its keys in order.
func (o *Object) MarshalJSONTo(enc *jsontext.Encoder) error {
	if err := enc.WriteToken(jsontext.BeginObject); err != nil {
		return err
	}
	if o != nil {
		for _, member := range o.Members {
			if err := enc.WriteToken(jsontext.String(member.Name)); err != nil {
				return err
			}
			if err := json.MarshalEncode(enc, member.Value); err != nil {
				return err
			}
		}
	}

	return enc.WriteToken(jsontext.EndObject)
}

// Decode parses a JSON document, keeping the order of every object's keys.
func Decode(data []byte) (any, error) {
	dec := jsontext.NewDecoder(bytes.NewReader(data))
	value, err := decode(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.ReadToken(); err == nil {
		return nil, errors.New("document: more than one JSON value")
	}

	return value, nil
}

func decode(dec *jsontext.Decoder) (any, error) {
	switch dec.PeekKind() {
	case '{':
		if _, err := dec.ReadToken(); err != nil {
			return nil, err
		}
		object := &Object{}
		for dec.PeekKind() != '}' {
			// The token is only valid until the next read, so take its string first.
			token, err := dec.ReadToken()
			if err != nil {
				return nil, err
			}
			name := token.String()
			value, err := decode(dec)
			if err != nil {
				return nil, err
			}
			object.Members = append(object.Members, Member{Name: name, Value: value})
		}
		_, err := dec.ReadToken()

		return object, err
	case '[':
		if _, err := dec.ReadToken(); err != nil {
			return nil, err
		}
		items := []any{}
		for dec.PeekKind() != ']' {
			value, err := decode(dec)
			if err != nil {
				return nil, err
			}
			items = append(items, value)
		}
		_, err := dec.ReadToken()

		return items, err
	case '0':
		value, err := dec.ReadValue()

		return value.Clone(), err
	}
	token, err := dec.ReadToken()
	if err != nil {
		return nil, err
	}
	switch token.Kind() {
	case '"':
		return token.String(), nil
	case 't', 'f':
		return token.Bool(), nil
	}

	return nil, nil
}

// Encode writes a document as compact JSON.
func Encode(value any) ([]byte, error) {
	return json.Marshal(value)
}

func isJSONAPI(document any) bool {
	object, ok := document.(*Object)

	return ok && (object.Has("data") || object.Has("errors"))
}

// resources calls each for every resource in a JSON:API document, in data and included.
func resources(document any, each func(resource *Object)) {
	object, ok := document.(*Object)
	if !ok {
		return
	}
	data, _ := object.Get("data")
	switch data := data.(type) {
	case []any:
		for _, item := range data {
			if resource, ok := item.(*Object); ok {
				each(resource)
			}
		}
	case *Object:
		each(data)
	}
	if included, ok := object.Get("included"); ok {
		if items, ok := included.([]any); ok {
			for _, item := range items {
				if resource, ok := item.(*Object); ok {
					each(resource)
				}
			}
		}
	}
}

// Types returns the resource types in a JSON:API document, in data and included.
func Types(document any) []string {
	var types []string
	resources(document, func(resource *Object) {
		if kind, ok := resource.Get("type"); ok {
			if kind, ok := kind.(string); ok && !slices.Contains(types, kind) {
				types = append(types, kind)
			}
		}
	})

	return types
}

// MapAttributes calls callback with the attributes of each resource whose type is listed, or of
// every resource when types is empty. A plain JSON object counts as one resource's attributes.
func MapAttributes(document any, types []string, callback func(attributes *Object)) {
	if !isJSONAPI(document) {
		if attributes, ok := document.(*Object); ok {
			callback(attributes)
		}

		return
	}
	resources(document, func(resource *Object) {
		kind, _ := resource.Get("type")
		if name, _ := kind.(string); len(types) > 0 && !slices.Contains(types, name) {
			return
		}
		if attributes, ok := resource.Get("attributes"); ok {
			if attributes, ok := attributes.(*Object); ok {
				callback(attributes)
			}
		}
	})
}

// RenameAttribute renames an attribute of the listed resource types, keeping the order of the
// keys, and moves error pointers that name it, so /data/attributes/full_name becomes
// /data/attributes/name and /full_name becomes /name.
func RenameAttribute(document any, types []string, from, to string) {
	MapAttributes(document, types, func(attributes *Object) { attributes.Rename(from, to) })

	object, ok := document.(*Object)
	if !ok {
		return
	}
	errs, _ := object.Get("errors")
	items, _ := errs.([]any)
	for _, item := range items {
		failure, _ := item.(*Object)
		source, _ := failure.getObject("source")
		pointer, _ := source.getString("pointer")
		for _, prefix := range []string{"/data/attributes/", "/"} {
			rest, found := strings.CutPrefix(pointer, prefix)
			if !found {
				continue
			}
			if rest == from || len(rest) > len(from) && rest[:len(from)+1] == from+"/" {
				source.Set("pointer", prefix+to+rest[len(from):])
			}

			break
		}
	}
}

// RemoveAttribute removes an attribute of the listed resource types.
func RemoveAttribute(document any, types []string, attribute string) {
	MapAttributes(document, types, func(attributes *Object) { attributes.Delete(attribute) })
}

// AddAttribute adds an attribute where it is missing, such as one a newer version removed,
// computing its value from the resource's other attributes.
func AddAttribute(document any, types []string, attribute string, value func(attributes *Object) any) {
	MapAttributes(document, types, func(attributes *Object) {
		if !attributes.Has(attribute) {
			attributes.Set(attribute, value(attributes))
		}
	})
}

func (o *Object) getObject(name string) (*Object, bool) {
	value, _ := o.Get(name)
	object, ok := value.(*Object)

	return object, ok
}

func (o *Object) getString(name string) (string, bool) {
	value, _ := o.Get(name)
	text, ok := value.(string)

	return text, ok
}
