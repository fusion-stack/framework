package fusionstack

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fusion-stack/laravel-go/document"
)

// Kind is what an attribute holds, which decides how it is rendered and how OpenAPI describes it.
type Kind int

// The kinds of attribute.
const (
	// String is text.
	String Kind = iota
	// Integer is a whole number.
	Integer
	// Number is a number that may have a fraction.
	Number
	// Boolean is true or false. Databases that store booleans as 0 and 1 are read as booleans.
	Boolean
	// Timestamp is a moment in time, rendered as 2026-11-30T09:00:00.000000Z, as Laravel renders
	// dates.
	Timestamp
	// JSON is a JSON value, stored as JSON text.
	JSON
)

// Attribute is one attribute of a resource type.
type Attribute struct {
	Name     string
	Column   string
	Kind     Kind
	Nullable bool
}

// Relationship is one relationship of a resource type.
type Relationship struct {
	Name    string
	Related string
	// ForeignKey is this table's column holding the related record's key for a to-one
	// relationship, or the related table's column holding this record's key for a to-many one.
	ForeignKey string
	// Many reports whether the relationship is to-many.
	Many bool
}

// description is a field's description, and for an attribute with fixed values, what each
// value means.
type description struct {
	text   string
	values [][2]string
}

// Resource is a JSON:API resource type stored in one table, such as orders. Register it in
// Config.Resources.
//
//	orders := fusionstack.NewResource("orders", "orders").
//		Attribute("reference", fusionstack.String).
//		Attribute("total_cents", fusionstack.Integer).
//		Attribute("created_at", fusionstack.Timestamp).
//		BelongsTo("customer", "customers", "customer_id")
type Resource struct {
	kind          string
	table         string
	key           string
	attributes    []Attribute
	relationships []Relationship
	descriptions  []struct {
		field string
		description
	}
}

// NewResource returns a resource type, such as orders, whose records are rows of table, keyed
// by id.
func NewResource(kind, table string) *Resource {
	return &Resource{kind: kind, table: table, key: "id"}
}

// Key sets the column holding each record's ID, when it is not id.
func (r *Resource) Key(column string) *Resource {
	r.key = column

	return r
}

// Attribute adds an attribute read from the column of the same name. Attributes render in the
// order they are added.
func (r *Resource) Attribute(name string, kind Kind) *Resource {
	return r.AttributeFrom(name, name, kind)
}

// AttributeFrom adds an attribute read from a column with another name.
func (r *Resource) AttributeFrom(name, column string, kind Kind) *Resource {
	r.attributes = append(r.attributes, Attribute{Name: name, Column: column, Kind: kind})

	return r
}

// Nullable marks the last added attribute as one that may be null.
func (r *Resource) Nullable() *Resource {
	if len(r.attributes) > 0 {
		r.attributes[len(r.attributes)-1].Nullable = true
	}

	return r
}

// BelongsTo adds a to-one relationship: this table's foreignKey column holds the related
// record's key.
func (r *Resource) BelongsTo(name, related, foreignKey string) *Resource {
	r.relationships = append(r.relationships, Relationship{Name: name, Related: related, ForeignKey: foreignKey})

	return r
}

// HasMany adds a to-many relationship: the related table's foreignKey column holds this record's
// key. Related records are listed by key.
func (r *Resource) HasMany(name, related, foreignKey string) *Resource {
	r.relationships = append(r.relationships, Relationship{Name: name, Related: related, ForeignKey: foreignKey, Many: true})

	return r
}

// Describe describes an attribute or relationship in the OpenAPI document, as PHP's #[Describe]
// does.
func (r *Resource) Describe(field, text string) *Resource {
	r.describe(field).text = text

	return r
}

// DescribeValues describes an attribute with fixed values, given as value, meaning pairs.
func (r *Resource) DescribeValues(field, text string, values ...[2]string) *Resource {
	d := r.describe(field)
	d.text, d.values = text, values

	return r
}

func (r *Resource) describe(field string) *description {
	for i := range r.descriptions {
		if r.descriptions[i].field == field {
			return &r.descriptions[i].description
		}
	}
	r.descriptions = append(r.descriptions, struct {
		field string
		description
	}{field: field})

	return &r.descriptions[len(r.descriptions)-1].description
}

// Name returns the type's name, such as orders.
func (r *Resource) Name() string { return r.kind }

func (r *Resource) relationship(name string) (Relationship, bool) {
	i := slices.IndexFunc(r.relationships, func(relationship Relationship) bool { return relationship.Name == name })
	if i < 0 {
		return Relationship{}, false
	}

	return r.relationships[i], true
}

// object renders a row as a resource object, with the attributes fields allows (all of them when
// fields is nil) and the given relationships.
func (r *Resource) object(row map[string]any, fields []string, relationships *document.Object) *document.Object {
	object := document.NewObject("id", idOf(row, r.key), "type", r.kind)
	attributes := &document.Object{}
	for _, attribute := range r.attributes {
		if fields != nil && !slices.Contains(fields, attribute.Name) {
			continue
		}
		attributes.Set(attribute.Name, render(attribute.Kind, row[attribute.Column]))
	}
	if attributes.Len() > 0 {
		object.Set("attributes", attributes)
	}
	if relationships.Len() > 0 {
		object.Set("relationships", relationships)
	}

	return object
}

// idOf returns a row's key as a JSON:API ID: always a string.
func idOf(row map[string]any, key string) string {
	return scalar(row[key])
}

// scalar returns a stored value as text, as it compares to IDs and foreign keys.
func scalar(value any) string {
	switch value := value.(type) {
	case nil:
		return ""
	case string:
		return value
	case []byte:
		return string(value)
	case time.Time:
		return value.UTC().Format(time.DateTime)
	}

	return fmt.Sprint(value)
}

// render returns a stored value as its attribute kind renders it.
func render(kind Kind, value any) any {
	if bytes, ok := value.([]byte); ok {
		value = string(bytes)
	}
	if value == nil {
		return nil
	}
	text, isText := value.(string)
	switch kind {
	case Integer:
		if isText {
			if n, err := strconv.ParseInt(text, 10, 64); err == nil {
				return n
			}
		}
	case Number:
		if isText {
			if n, err := strconv.ParseFloat(text, 64); err == nil {
				return n
			}
		}
	case Boolean:
		switch value := value.(type) {
		case int64:
			return value != 0
		case float64:
			return value != 0
		case string:
			return value != "" && value != "0" && value != "false"
		}
	case Timestamp:
		if moment, ok := value.(time.Time); ok {
			return laravelDate(moment)
		}
		if isText {
			if moment, ok := parseStoredTime(text); ok {
				return laravelDate(moment)
			}
		}
	case JSON:
		if isText {
			if decoded, err := document.Decode([]byte(text)); err == nil {
				return decoded
			}
		}
	}

	return value
}

// laravelDate renders a time as Laravel renders dates: 2026-11-30T09:00:00.000000Z.
func laravelDate(moment time.Time) string {
	return moment.UTC().Format("2006-01-02T15:04:05.000000Z")
}

// parseStoredTime reads a stored time: RFC 3339, or 2026-11-30 09:00:00 in UTC as Laravel stores
// them.
func parseStoredTime(text string) (time.Time, bool) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999999Z07:00", "2006-01-02 15:04:05.999999999"} {
		if moment, err := time.Parse(layout, strings.TrimSpace(text)); err == nil {
			return moment, true
		}
	}

	return time.Time{}, false
}
