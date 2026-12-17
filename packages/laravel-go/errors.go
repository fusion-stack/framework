package fusionstack

import (
	"cmp"
	_ "embed"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/fusion-stack/laravel-go/document"
)

// ContentType is the media type of Fusion Stack error documents.
const ContentType = "application/vnd.api+json"

//go:embed resources/error-codes.json
var errorCodesJSON []byte

type entry struct {
	Code        string `json:"code"`
	Status      int    `json:"status"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

// table is the shared error table, spec/error-codes.json, which every Fusion Stack server package
// sends.
var table = func() (table struct {
	Codes     []entry           `json:"codes"`
	Fallbacks map[string]string `json:"fallbacks"`
}) {
	if err := json.Unmarshal(errorCodesJSON, &table); err != nil {
		panic("fusionstack: resources/error-codes.json is invalid: " + err.Error())
	}

	return table
}()

// ErrorCode is a machine-readable error code with the HTTP status it is sent with and a short
// title. An application implements it for its own codes, such as invoice_not_finalised.
type ErrorCode interface {
	// Code is the code, such as invalid_api_version.
	Code() string
	// Status is the HTTP status the code is sent with.
	Status() int
	// Title is a short, human-readable summary that does not change between occurrences.
	Title() string
}

// Code is one of the error codes Fusion Stack itself sends. Their statuses and titles come from
// the shared error table, so every server package sends the same ones.
type Code string

// The error codes Fusion Stack itself sends, in the order of the shared error table.
const (
	CodeBadRequest                    Code = "bad_request"
	CodeUnauthenticated               Code = "unauthenticated"
	CodeForbidden                     Code = "forbidden"
	CodeInsufficientScope             Code = "insufficient_scope"
	CodeNotFound                      Code = "not_found"
	CodeMethodNotAllowed              Code = "method_not_allowed"
	CodeConflict                      Code = "conflict"
	CodeValidationFailed              Code = "validation_failed"
	CodeRateLimited                   Code = "rate_limited"
	CodeInvalidAPIVersion             Code = "invalid_api_version"
	CodeAPIVersionRetired             Code = "api_version_retired"
	CodeAPIVersionBrownout            Code = "api_version_brownout"
	CodeEndpointUnavailableForVersion Code = "endpoint_unavailable_for_version"
	CodeInvalidInclude                Code = "invalid_include"
	CodeInvalidFieldset               Code = "invalid_fieldset"
	CodeInvalidFilter                 Code = "invalid_filter"
	CodeInvalidSort                   Code = "invalid_sort"
	CodeInvalidPage                   Code = "invalid_page"
	CodeInvalidIdempotencyKey         Code = "invalid_idempotency_key"
	CodeIdempotencyKeyMismatch        Code = "idempotency_key_mismatch"
	CodeIdempotencyInProgress         Code = "idempotency_in_progress"
	CodeHTTPError                     Code = "http_error"
	CodeServerError                   Code = "server_error"
	CodeServiceUnavailable            Code = "service_unavailable"
)

func (c Code) entry() entry {
	for _, entry := range table.Codes {
		if entry.Code == string(c) {
			return entry
		}
	}
	panic(fmt.Sprintf("fusionstack: %q is not in the shared error table", string(c)))
}

// Code returns the code as it is sent, such as invalid_api_version.
func (c Code) Code() string { return string(c) }

// Status returns the HTTP status the code is sent with.
func (c Code) Status() int { return c.entry().Status }

// Title returns the code's title from the shared error table.
func (c Code) Title() string { return c.entry().Title }

// Description returns what the code means, for API docs.
func (c Code) Description() string { return c.entry().Description }

// CodeForStatus returns the code for an HTTP error status that has no more specific code.
func CodeForStatus(status int) Code {
	if code, ok := table.Fallbacks[strconv.Itoa(status)]; ok {
		return Code(code)
	}
	if status >= 500 {
		return Code(table.Fallbacks["server"])
	}

	return Code(table.Fallbacks["default"])
}

// Error is an error with a Fusion Stack error code, rendered as one JSON:API error object.
// Return it from a handler or middleware with web.Fail:
//
//	return web.Fail(fusionstack.NewError(fusionstack.CodeConflict, "The order has already shipped.").
//		Pointer("/data/attributes/status"))
type Error struct {
	code   string
	status int
	title  string
	detail string
	source document.Object
	links  document.Object
	meta   document.Object
	header http.Header
}

// NewError returns an error with the code's status and title.
func NewError(code ErrorCode, detail string) *Error {
	return &Error{code: code.Code(), status: code.Status(), title: code.Title(), detail: detail, header: http.Header{}}
}

// NotFound returns a not_found error for a record that does not exist, worded without naming the
// model.
func NotFound() *Error {
	return NewError(CodeNotFound, "The requested resource could not be found.")
}

// Pointer points at the request document member at fault, as a JSON pointer such as
// /data/attributes/email.
func (e *Error) Pointer(pointer string) *Error {
	e.source.Set("pointer", pointer)

	return e
}

// Parameter names the query parameter at fault, such as include.
func (e *Error) Parameter(parameter string) *Error {
	e.source.Set("parameter", parameter)

	return e
}

// SourceHeader names the request header at fault, such as Api-Version.
func (e *Error) SourceHeader(header string) *Error {
	e.source.Set("header", header)

	return e
}

// Link adds a link, such as about to an upgrade guide.
func (e *Error) Link(name, url string) *Error {
	e.links.Set(name, url)

	return e
}

// Meta adds a meta member, such as latest_version.
func (e *Error) Meta(key string, value any) *Error {
	e.meta.Set(key, value)

	return e
}

// WithHeader adds a response header, such as Retry-After.
func (e *Error) WithHeader(name, value string) *Error {
	e.header.Set(name, value)

	return e
}

// Code returns the error's code, such as invalid_api_version.
func (e *Error) Code() string { return e.code }

// StatusCode returns the HTTP status the error is sent with.
func (e *Error) StatusCode() int { return e.status }

// Header returns the headers the error's response carries.
func (e *Error) Header() http.Header { return e.header }

// Error returns the error's detail.
func (e *Error) Error() string { return e.detail }

func (e *Error) object() *document.Object {
	return errorObject(e.status, e.code, e.title, e.detail, &e.source, &e.links, &e.meta)
}

// errorObject is one error object, with empty members left out, in the order the PHP package
// writes them.
func errorObject(status int, code, title, detail string, source, links, meta *document.Object) *document.Object {
	object := document.NewObject("status", strconv.Itoa(status), "code", code, "title", title, "detail", detail)
	for _, part := range []struct {
		name  string
		value *document.Object
	}{{"source", source}, {"links", links}, {"meta", meta}} {
		if part.value.Len() > 0 {
			// A copy, so adding the request ID never changes an error a handler keeps.
			object.Set(part.name, &document.Object{Members: slices.Clone(part.value.Members)})
		}
	}

	return object
}

// reason returns the status's reason phrase, such as Not Found.
func reason(status int) string {
	return cmp.Or(http.StatusText(status), "Error")
}

// title returns the title of a code sent with a status: http_error takes the status's reason
// phrase.
func title(code Code, status int) string {
	if code == CodeHTTPError {
		return reason(status)
	}

	return code.Title()
}

// pathMatches reports whether the path matches one of the patterns, where * matches anything.
func pathMatches(patterns []string, path string) bool {
	path = strings.TrimPrefix(path, "/")

	return slices.ContainsFunc(patterns, func(pattern string) bool {
		return glob(strings.TrimPrefix(pattern, "/"), path)
	})
}

// render renders every error on the configured paths as a JSON:API error document. It is the
// package's web.Errors Render function, so it runs for every error the application renders,
// including a 404 for a path no route matches.
func (f *FusionStack) render(r *web.Request, err error) *web.Response {
	if !pathMatches(f.config.ErrorPaths, r.URL.Path) {
		return nil
	}

	status := web.StatusOf(err)
	objects := f.objects(r, err, status)
	id := RequestID(r)
	if f.config.RequestIDs && id != "" {
		for _, object := range objects {
			meta, ok := object.Get("meta")
			if !ok {
				meta = &document.Object{}
				object.Set("meta", meta)
			}
			meta.(*document.Object).Set("request_id", id)
		}
	}

	body, encodeErr := document.Encode(document.NewObject("errors", objects))
	if encodeErr != nil {
		return nil
	}
	res := web.Text(string(body)).WithStatus(status).WithHeader("Content-Type", ContentType)
	// The default renderer copies these headers, such as a 405's Allow, but it does not run when
	// this one renders the error.
	if withStatus, ok := errors.AsType[*web.Error](err); ok {
		maps.Copy(res.Header, withStatus.Header)
	}
	if f.config.RequestIDs && id != "" {
		res.Header.Set(RequestIDHeader, id)
	}

	return res
}

func (f *FusionStack) objects(r *web.Request, err error, status int) []*document.Object {
	if apiError, ok := errors.AsType[*Error](err); ok {
		return []*document.Object{apiError.object()}
	}
	if invalid, ok := errors.AsType[*web.InputError](err); ok {
		return validationErrors(invalid, r, status)
	}
	if _, ok := errors.AsType[*db.NotFoundError](err); ok {
		return []*document.Object{NotFound().object()}
	}

	code := CodeForStatus(status)
	path := strings.TrimPrefix(r.URL.Path, "/")
	// The API group's fallback answers paths no route matches, so it counts as no route.
	unmatched := r.Route().URI == "" || strings.HasSuffix(r.Route().URI, "{fallback...}")
	var detail string
	switch {
	case status >= 500:
		detail = "An unexpected error occurred."
	case unmatched && status == http.StatusNotFound:
		detail = fmt.Sprintf("The route %s could not be found.", path)
	case unmatched && status == http.StatusMethodNotAllowed:
		allow := ""
		if withStatus, ok := errors.AsType[*web.Error](err); ok {
			allow = withStatus.Header.Get("Allow")
		}
		detail = fmt.Sprintf("The %s method is not supported for route %s. Supported methods: %s.", r.Method, path, allow)
	default:
		detail = web.PublicMessage(r, err)
		if detail == "" || detail == reason(status) {
			detail = title(code, status)
		}
	}

	return []*document.Object{errorObject(status, string(code), title(code, status), detail, nil, nil, nil)}
}

func validationErrors(invalid *web.InputError, r *web.Request, status int) []*document.Object {
	var objects []*document.Object
	for _, field := range invalid.Fields {
		source := sourceOf(field.Field, r)
		for _, message := range field.Messages {
			objects = append(objects, errorObject(status, string(CodeValidationFailed), title(CodeValidationFailed, status), withoutFieldName(message, field.Field), source, nil, nil))
		}
	}

	return objects
}

// withoutFieldName replaces the field's name in a validation message with "this field", so "The
// email field is required." becomes "This field is required.". The source says which field; the
// message must not name it, because the name differs between API versions.
func withoutFieldName(message, field string) string {
	last := field[strings.LastIndex(field, ".")+1:]
	names := slices.Compact([]string{field, strings.ReplaceAll(field, "_", " "), last, strings.ReplaceAll(last, "_", " ")})
	for _, name := range names {
		pattern := regexp.MustCompile(`(?i)\b(the)(?: selected)? ` + regexp.QuoteMeta(name) + `(?: field)?\b`)
		if pattern.MatchString(message) {
			return pattern.ReplaceAllStringFunc(message, func(match string) string {
				if strings.HasPrefix(match, "T") {
					return "This field"
				}

				return "this field"
			})
		}
	}

	return message
}

// sourceOf returns the query parameter or request document member a validated field came from.
// In a JSON:API document a bare field name refers to an attribute.
func sourceOf(field string, r *web.Request) *document.Object {
	segments := strings.Split(field, ".")

	// A GET or HEAD request has no body, so each field is a query parameter, even one left out.
	inQuery := r.Method == http.MethodGet || r.Method == http.MethodHead
	for pair := range strings.SplitSeq(r.URL.RawQuery, "&") {
		key, _, _ := strings.Cut(pair, "=")
		if key == segments[0] || strings.HasPrefix(key, segments[0]+"[") || strings.HasPrefix(key, segments[0]+"%5B") {
			inQuery = true
		}
	}
	if inQuery {
		parameter := segments[0]
		for _, segment := range segments[1:] {
			parameter += "[" + segment + "]"
		}

		return document.NewObject("parameter", parameter)
	}

	if segments[0] != "data" && strings.Contains(r.Header.Get("Content-Type"), ContentType) {
		segments = append([]string{"data", "attributes"}, segments...)
	}
	var pointer strings.Builder
	for _, segment := range segments {
		pointer.WriteString("/" + strings.ReplaceAll(strings.ReplaceAll(segment, "~", "~0"), "/", "~1"))
	}

	return document.NewObject("pointer", pointer.String())
}
