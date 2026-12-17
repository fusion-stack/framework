package fusionstack

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/web"

	"github.com/fusion-stack/laravel-go/document"
)

// VersionHeader pins a request to a version, and responses echo it.
const VersionHeader = "Api-Version"

// Version is a date-based API version: YYYY-MM-DD with an optional release name, as in
// 2027-01-15.atlas. Versions compare by date; the name is a label for the release the version
// belongs to.
type Version struct {
	// Date is the version's date, YYYY-MM-DD.
	Date string
	// Name is the release name, such as atlas, or "".
	Name string
}

var releaseName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// ParseVersion parses a version, and reports false when it is not YYYY-MM-DD[.name] or the date
// does not exist.
func ParseVersion(value string) (Version, bool) {
	date, name, named := strings.Cut(value, ".")
	if _, err := time.Parse(time.DateOnly, date); err != nil || len(date) != len(time.DateOnly) {
		return Version{}, false
	}
	if named && !releaseName.MatchString(name) {
		return Version{}, false
	}

	return Version{Date: date, Name: name}, true
}

func mustVersion(value string) (Version, error) {
	version, ok := ParseVersion(value)
	if !ok {
		return Version{}, fmt.Errorf("[%s] is not a valid API version. Use YYYY-MM-DD or YYYY-MM-DD.name", value)
	}

	return version, nil
}

// String returns the version as clients send it, such as 2026-11-30.atlas.
func (v Version) String() string {
	if v.Name == "" {
		return v.Date
	}

	return v.Date + "." + v.Name
}

// VersionChange is one backwards-incompatible change, registered under the version that
// introduced it.
//
// Routes are named by method and URI pattern, as GET /v1/orders/{order}/summary; * matches
// anything. Resources are JSON:API types, such as customers, or route patterns.
type VersionChange struct {
	// Description says what changed, for the changelog.
	Description string
	// Resources lists the resource types or routes the transforms apply to. Empty means every
	// response.
	Resources []string
	// AddedRoutes are routes this version added: older versions get a 404.
	AddedRoutes []string
	// RemovedRoutes are routes this version removed: it and newer versions get a 404.
	RemovedRoutes []string
	// UnavailableToOlderVersions are routes older versions may no longer use: they get a 410
	// endpoint_unavailable_for_version.
	UnavailableToOlderVersions []string
	// Legacy lists routes that older versions keep being served by a frozen handler.
	Legacy []LegacyRoute
	// TransformRequest upgrades a request document from the older shape to this version's shape.
	// Fusion Stack also runs it on a probe document to learn the latest names of the fields an
	// older client filters, sorts and selects by.
	TransformRequest func(document *document.Object)
	// TransformResponse downgrades a response document from this version's shape to the older
	// shape. The document comes from the document package's Decode.
	TransformResponse func(document any)
}

// LegacyRoute serves a route to versions older than the change that froze it.
type LegacyRoute struct {
	// Route is the route's method and URI pattern, such as GET /v1/orders/{order}/invoice.
	Route string
	// Handler is the frozen handler.
	Handler web.Handler
}

// Deprecation is when a deprecated version stops working, and the brownouts before then. Times
// are UTC, as 2027-06-01 or 2027-05-04 14:00.
type Deprecation struct {
	// Since is when the version was deprecated. "" means the next released version's date.
	Since string
	// Sunset is when the version stops working, or "" for not yet.
	Sunset string
	// Brownouts are windows when the version is switched off as a reminder.
	Brownouts []Brownout
}

// Brownout is a window, in UTC, when a deprecated version is switched off as a reminder.
type Brownout struct {
	Start, End string
}

// KeepEvery stops Versioning from deprecating older versions by their age.
const KeepEvery = -1

// Versioning is the versioning configuration, mirroring api.versions in the PHP package.
type Versioning struct {
	// Latest is the newest released version.
	Latest string
	// Default is the version for requests without an Api-Version header. "" means Latest.
	Default string
	// Versions lists each version with the changes it introduced. A version with only additive
	// changes is listed with none.
	Versions map[string][]VersionChange
	// Retired versions get a 410 api_version_retired.
	Retired []string
	// Keep is how many of the newest released versions are not deprecated by their age: 0 means
	// 2, and KeepEvery keeps them all.
	Keep int
	// Deprecated deprecates versions explicitly.
	Deprecated map[string]Deprecation
	// UpgradeGuideURL is where retired and brownout errors link to.
	UpgradeGuideURL string
	// ChangelogURL is where the Link header of deprecated versions points.
	ChangelogURL string
}

// deprecation is a version's deprecation, as times.
type deprecation struct {
	since     time.Time
	sunset    time.Time
	brownouts [][2]time.Time
}

func (d deprecation) brownoutEnd(now time.Time) (time.Time, bool) {
	for _, window := range d.brownouts {
		if !now.Before(window[0]) && now.Before(window[1]) {
			return window[1], true
		}
	}

	return time.Time{}, false
}

// registry is the API's versions, built and checked from Versioning.
type registry struct {
	versions     map[string]Version // by date
	latest       Version
	defaults     Version
	retired      map[string]bool
	changes      map[string][]VersionChange // by date
	dates        []string                   // dates with changes, oldest first
	deprecations map[string]deprecation
	upgradeGuide string
	changelog    string
}

// moment parses YYYY-MM-DD, YYYY-MM-DD HH:MM or YYYY-MM-DD HH:MM:SS in UTC.
func moment(value, field string) (time.Time, error) {
	for _, layout := range []string{time.DateOnly, "2006-01-02 15:04", time.DateTime} {
		if parsed, err := time.Parse(layout, strings.TrimSpace(value)); err == nil {
			return parsed, nil
		}
	}

	return time.Time{}, fmt.Errorf(`%s needs dates such as "2027-06-01" or "2027-05-04 14:00"`, field)
}

// newRegistry builds the registry, returning an error for configuration the PHP package rejects.
func newRegistry(config *Versioning) (*registry, error) {
	latest, err := mustVersion(config.Latest)
	if err != nil {
		return nil, err
	}
	defaults := latest
	if config.Default != "" {
		if defaults, err = mustVersion(config.Default); err != nil {
			return nil, err
		}
	}
	reg := &registry{
		versions:     map[string]Version{},
		latest:       latest,
		defaults:     defaults,
		retired:      map[string]bool{},
		changes:      map[string][]VersionChange{},
		deprecations: map[string]deprecation{},
		upgradeGuide: config.UpgradeGuideURL,
		changelog:    config.ChangelogURL,
	}

	known := []Version{latest, defaults}
	for _, name := range slices.Sorted(maps.Keys(config.Versions)) {
		version, err := mustVersion(name)
		if err != nil {
			return nil, err
		}
		known = append(known, version)
		reg.changes[version.Date] = config.Versions[name]
	}
	reg.dates = slices.Sorted(maps.Keys(reg.changes))
	var retired []Version
	for _, name := range config.Retired {
		version, err := mustVersion(name)
		if err != nil {
			return nil, err
		}
		retired = append(retired, version)
		reg.retired[version.Date] = true
	}
	known = append(known, retired...)

	for _, version := range append([]Version{defaults}, retired...) {
		if version.Date > latest.Date {
			return nil, fmt.Errorf("API version [%s] is newer than the latest version [%s]", version, latest)
		}
	}
	for _, version := range known {
		if existing, ok := reg.versions[version.Date]; ok && existing.Name != version.Name {
			return nil, fmt.Errorf("API versions [%s] and [%s] share a date. Each date can have only one version", existing, version)
		}
		reg.versions[version.Date] = version
	}
	for _, version := range []Version{latest, defaults} {
		if reg.retired[version.Date] {
			return nil, fmt.Errorf("API version [%s] is the latest or default version, so it cannot be retired", version)
		}
	}

	var released []Version
	for _, date := range slices.Sorted(maps.Keys(reg.versions)) {
		if date <= latest.Date && !reg.retired[date] {
			released = append(released, reg.versions[date])
		}
	}

	keep := config.Keep
	if keep == 0 {
		keep = 2
	}
	if keep > 0 {
		for i := 0; i+keep < len(released); i++ {
			since, err := moment(released[i+keep].Date, "Keep")
			if err != nil {
				return nil, err
			}
			reg.deprecations[released[i].Date] = deprecation{since: since}
		}
	} else if keep != KeepEvery {
		return nil, fmt.Errorf("keep must be at least 1, or KeepEvery to keep every version")
	}

	for _, key := range slices.Sorted(maps.Keys(config.Deprecated)) {
		settings := config.Deprecated[key]
		version, err := mustVersion(key)
		if err != nil {
			return nil, err
		}
		if known, ok := reg.versions[version.Date]; !ok || version.Name != "" && version.Name != known.Name {
			return nil, fmt.Errorf("API version [%s] is deprecated but is not a version of this API", key)
		}
		if version.Date >= latest.Date {
			return nil, fmt.Errorf("API version [%s] is the latest version or newer, so it cannot be deprecated", key)
		}
		next := latest
		if i := slices.IndexFunc(released, func(newer Version) bool { return newer.Date > version.Date }); i >= 0 {
			next = released[i]
		}
		field := "Deprecated[" + key + "]"
		var entry deprecation
		if entry.since, err = moment(cmp.Or(settings.Since, next.Date), field); err != nil {
			return nil, err
		}
		if settings.Sunset != "" {
			if entry.sunset, err = moment(settings.Sunset, field); err != nil {
				return nil, err
			}
		}
		for _, window := range settings.Brownouts {
			start, err := moment(window.Start, field)
			if err != nil {
				return nil, err
			}
			end, err := moment(window.End, field)
			if err != nil {
				return nil, err
			}
			if !end.After(start) {
				return nil, fmt.Errorf("a brownout in %s ends before it starts", field)
			}
			entry.brownouts = append(entry.brownouts, [2]time.Time{start, end})
		}
		reg.deprecations[version.Date] = entry
	}

	return reg, nil
}

// find returns the released version for a requested one. A request that also names a release
// must name the same release.
func (reg *registry) find(requested Version) (Version, bool) {
	version, ok := reg.versions[requested.Date]
	if !ok || version.Date > reg.latest.Date || requested.Name != "" && requested.Name != version.Name {
		return Version{}, false
	}

	return version, true
}

func (reg *registry) deprecation(version Version) (deprecation, bool) {
	if reg.retired[version.Date] {
		return deprecation{}, false
	}
	d, ok := reg.deprecations[version.Date]

	return d, ok
}

func (reg *registry) isRetired(version Version, now time.Time) bool {
	if reg.retired[version.Date] {
		return true
	}
	d, ok := reg.deprecation(version)

	return ok && !d.sunset.IsZero() && !now.Before(d.sunset)
}

func (reg *registry) about(err *Error) *Error {
	if reg.upgradeGuide != "" {
		err.Link("about", reg.upgradeGuide)
	}

	return err
}

// resolve returns the version for a request's Api-Version header, or the error to send.
func (reg *registry) resolve(header string, now time.Time) (Version, *Error) {
	header = strings.TrimSpace(header)
	if header == "" {
		return reg.defaults, nil
	}
	latest := reg.latest.String()
	requested, ok := ParseVersion(header)
	version, found := reg.find(requested)
	if !ok || !found {
		return Version{}, NewError(CodeInvalidAPIVersion, fmt.Sprintf("[%s] is not a version of this API. The latest version is %s.", header, latest)).
			Meta("latest_version", latest)
	}

	if reg.isRetired(version, now) {
		return Version{}, reg.about(NewError(CodeAPIVersionRetired, fmt.Sprintf("API version %s has been retired. Upgrade to %s.", version, latest)).
			Meta("latest_version", latest))
	}

	if d, ok := reg.deprecation(version); ok {
		if end, ok := d.brownoutEnd(now); ok {
			sunset := ""
			if !d.sunset.IsZero() {
				sunset = " that it stops working on " + d.sunset.Format(time.DateOnly)
			}
			err := NewError(CodeAPIVersionBrownout, fmt.Sprintf("API version %s is deprecated and is switched off until %s UTC as a reminder%s. Upgrade to %s.", version, end.Format(time.DateTime), sunset, latest)).
				Meta("latest_version", latest).
				Meta("brownout_ends_at", end.Format(time.RFC3339))
			if !d.sunset.IsZero() {
				err.Meta("sunset", d.sunset.Format(time.RFC3339))
			}

			return Version{}, reg.about(err).WithHeader("Retry-After", fmt.Sprint(max(int(end.Sub(now).Seconds()), 1)))
		}
	}

	return version, nil
}

// routeAvailable returns the error for a route that does not exist in the version, using the
// routes version changes added, removed or made unavailable.
func (reg *registry) routeAvailable(route, method, path string, version Version) *Error {
	for _, date := range reg.dates {
		older := version.Date < date
		for _, change := range reg.changes[date] {
			if older && matchesAny(change.AddedRoutes, route) || !older && matchesAny(change.RemovedRoutes, route) {
				return NewError(CodeNotFound, fmt.Sprintf("The route %s could not be found.", path))
			}
			if older && matchesAny(change.UnavailableToOlderVersions, route) {
				introduced := reg.versions[date].String()

				return reg.about(NewError(CodeEndpointUnavailableForVersion, fmt.Sprintf("%s /%s is not available in API version %s. Upgrade to %s or later to use it.", method, path, version, introduced)).
					Meta("minimum_version", introduced).
					Meta("latest_version", reg.latest.String()))
			}
		}
	}

	return nil
}

// legacyHandler returns the frozen handler that serves the route to the version, and the date of
// the change that froze it. The oldest such change wins, since its handler is the closest to the
// client's shape.
func (reg *registry) legacyHandler(route string, version Version) (web.Handler, string) {
	for _, date := range reg.dates {
		if date <= version.Date {
			continue
		}
		for _, change := range reg.changes[date] {
			for _, legacy := range change.Legacy {
				if glob(legacy.Route, route) {
					return legacy.Handler, date
				}
			}
		}
	}

	return nil, ""
}

// changesAfter returns the changes introduced after the version and before the date before, or
// every later one when before is "", oldest first.
func (reg *registry) changesAfter(version Version, before string) []VersionChange {
	var changes []VersionChange
	for _, date := range reg.dates {
		if date > version.Date && (before == "" || date < before) {
			changes = append(changes, reg.changes[date]...)
		}
	}

	return changes
}

func matchesAny(patterns []string, route string) bool {
	return slices.ContainsFunc(patterns, func(pattern string) bool { return glob(pattern, route) })
}

// appliesTo reports whether a change applies to a document with these resource types, on this
// route.
func appliesTo(change VersionChange, types []string, route string) bool {
	return len(change.Resources) == 0 || slices.ContainsFunc(change.Resources, func(resource string) bool {
		return slices.Contains(types, resource) || glob(resource, route)
	})
}

// glob reports whether text matches pattern, where * matches any run of characters.
func glob(pattern, text string) bool {
	parts := strings.Split(pattern, "*")
	rest, ok := strings.CutPrefix(text, parts[0])
	if !ok {
		return false
	}
	if len(parts) == 1 {
		return rest == ""
	}
	last := parts[len(parts)-1]
	for _, part := range parts[1 : len(parts)-1] {
		i := strings.Index(rest, part)
		if i < 0 {
			return false
		}
		rest = rest[i+len(part):]
	}

	return len(rest) >= len(last) && strings.HasSuffix(rest, last)
}

const (
	attributeMarker    = "\x00fusion-stack:attribute"
	relationshipMarker = "\x00fusion-stack:relationship"
)

// upgradeName returns the latest version's names for a resource type and, when field is not "",
// one of its attributes or relationships, given the names an older version uses. It runs each
// change's request transform over a probe document, oldest change first.
func upgradeName(changes []VersionChange, route, kind, field string) (string, string) {
	for _, change := range changes {
		if change.TransformRequest != nil && appliesTo(change, []string{kind}, route) {
			kind, field = probe(kind, field, func(doc any) { change.TransformRequest(doc.(*document.Object)) })
		}
	}

	return kind, field
}

// downgradeName returns the older version's names, given the latest names: the reverse of
// upgradeName, for naming fields in errors the way the client knows them.
func downgradeName(changes []VersionChange, route, kind, field string) (string, string) {
	for i := len(changes) - 1; i >= 0; i-- {
		if changes[i].TransformResponse != nil && appliesTo(changes[i], []string{kind}, route) {
			kind, field = probe(kind, field, changes[i].TransformResponse)
		}
	}

	return kind, field
}

// probe runs a transform over a document holding one resource of the type, whose attribute and
// relationship named field hold markers, and reads the names the markers end up under. A field
// the change removes keeps its name.
func probe(kind, field string, transform func(doc any)) (string, string) {
	resource := document.NewObject("type", kind)
	if field != "" {
		resource.Set("attributes", document.NewObject(field, attributeMarker))
		resource.Set("relationships", document.NewObject(field, document.NewObject("data", relationshipMarker)))
	}
	doc := document.NewObject("data", resource)
	transform(doc)

	value, _ := doc.Get("data")
	data, ok := value.(*document.Object)
	if !ok {
		return kind, field
	}
	if newKind, ok := data.Get("type"); ok {
		if newKind, ok := newKind.(string); ok {
			kind = newKind
		}
	}
	if field == "" {
		return kind, ""
	}
	for _, part := range []struct{ member, marker string }{{"attributes", attributeMarker}, {"relationships", relationshipMarker}} {
		within, _ := data.Get(part.member)
		path := findMarker(within, part.marker)
		if part.member == "relationships" && len(path) > 1 {
			path = path[:1]
		}
		// Whichever marker moved: a field is an attribute or a relationship, not both.
		if len(path) > 0 && !(len(path) == 1 && path[0] == field) {
			return kind, strings.Join(path, ".")
		}
	}

	return kind, field
}

// findMarker returns the keys leading to marker inside value, or nil.
func findMarker(value any, marker string) []string {
	switch value := value.(type) {
	case string:
		if value == marker {
			return []string{}
		}
	case *document.Object:
		for _, member := range value.Members {
			if path := findMarker(member.Value, marker); path != nil {
				return append([]string{member.Name}, path...)
			}
		}
	case []any:
		for i, item := range value {
			if path := findMarker(item, marker); path != nil {
				return append([]string{strconv.Itoa(i)}, path...)
			}
		}
	}

	return nil
}
