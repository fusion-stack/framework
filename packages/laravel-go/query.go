package fusionstack

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/fusion-stack/laravel-go/document"
)

// FilterFunc is a filter written in code, such as a search across columns. It gets the query,
// the operator and the value, and returns the query with its condition added.
type FilterFunc func(query *db.Query, operator, value string) *db.Query

// ScopeFunc restricts a query to the records the caller may see, such as by account. It runs
// before filters, sorts and pagination, so no query parameter can reach past it.
type ScopeFunc func(query *db.Query, r *web.Request) *db.Query

type filter struct {
	name      string
	operators []string
	apply     FilterFunc
}

var operators = []string{"eq", "ne", "gt", "gte", "lt", "lte", "in"}

// ApiQuery is the query behind a JSON:API endpoint: what clients may include, select, filter and
// sort by, and how results are paginated, as the PHP package's ApiQuery reads them. Anything it
// does not list is rejected with a 400 naming the query parameter. Clients on an older version
// use that version's names; version changes translate them, so the lists here use the latest
// names.
//
//	var orders = fusionstack.NewQuery("orders").
//		Includes("customer").
//		Fields("orders", "reference", "status", "customer").
//		Filter("status", "eq", "in").
//		Sorts("created_at", "reference").
//		DefaultSort("-created_at")
//
//	func Index(r *web.Request) *web.Response {
//		return orders.Paginate(r)
//	}
type ApiQuery struct {
	kind         string
	includes     []string
	fields       []fieldset
	filters      []filter
	sorts        []string
	defaultSort  string
	offset       bool
	total        bool
	descriptions [][2]string
	scope        ScopeFunc
}

type fieldset struct {
	kind   string
	fields []string
}

// NewQuery returns a query for the resource type, which must be in Config.Resources. Results use
// cursor pagination until Offset says otherwise.
func NewQuery(kind string) *ApiQuery {
	return &ApiQuery{kind: kind}
}

// clone returns a copy, so each builder method leaves the query it was called on unchanged.
func (q *ApiQuery) clone() *ApiQuery {
	c := *q
	c.includes = slices.Clone(q.includes)
	c.fields = slices.Clone(q.fields)
	c.filters = slices.Clone(q.filters)
	c.sorts = slices.Clone(q.sorts)
	c.descriptions = slices.Clone(q.descriptions)

	return &c
}

// Includes lists relationship paths clients may include, such as customer or customer.orders.
// Listing a nested path allows its parents too.
func (q *ApiQuery) Includes(paths ...string) *ApiQuery {
	c := q.clone()
	c.includes = append(c.includes, paths...)

	return c
}

// Fields lists the fields clients may select with fields[type]=a,b, for one resource type.
func (q *ApiQuery) Fields(kind string, fields ...string) *ApiQuery {
	c := q.clone()
	c.fields = append(c.fields, fieldset{kind: kind, fields: fields})

	return c
}

// Filter adds a column filter with the operators it allows: eq, ne, gt, gte, lt, lte and in.
// filter[status]=paid uses eq; filter[total][gte]=100 names the operator. It panics when an
// operator is not one of those.
func (q *ApiQuery) Filter(name string, allowed ...string) *ApiQuery {
	for _, operator := range allowed {
		if !slices.Contains(operators, operator) {
			panic(fmt.Sprintf("fusionstack: filter [%s] lists unknown operator [%s]", name, operator))
		}
	}
	c := q.clone()
	c.filters = append(c.filters, filter{name: name, operators: allowed})

	return c
}

// FilterFunc adds a filter written in code, such as a search across columns, with the operators
// it accepts.
func (q *ApiQuery) FilterFunc(name string, allowed []string, apply FilterFunc) *ApiQuery {
	c := q.clone()
	c.filters = append(c.filters, filter{name: name, operators: allowed, apply: apply})

	return c
}

// Describe describes a filter for the OpenAPI document, such as what search matches.
func (q *ApiQuery) Describe(filter, text string) *ApiQuery {
	c := q.clone()
	c.descriptions = slices.DeleteFunc(c.descriptions, func(d [2]string) bool { return d[0] == filter })
	c.descriptions = append(c.descriptions, [2]string{filter, text})

	return c
}

// Sorts lists the columns clients may sort by with sort=-created_at,name.
func (q *ApiQuery) Sorts(columns ...string) *ApiQuery {
	c := q.clone()
	c.sorts = append(c.sorts, columns...)

	return c
}

// DefaultSort sets the sort when the request has none, such as -created_at. Without one,
// results are sorted by key.
func (q *ApiQuery) DefaultSort(sort string) *ApiQuery {
	c := q.clone()
	c.defaultSort = sort

	return c
}

// Offset switches to page[size] and page[number] pagination. With total, responses count every
// result, which costs a query, and add a last link.
func (q *ApiQuery) Offset(total bool) *ApiQuery {
	c := q.clone()
	c.offset, c.total = true, total

	return c
}

// Scope restricts the query to the records the caller may see.
func (q *ApiQuery) Scope(scope ScopeFunc) *ApiQuery {
	c := q.clone()
	c.scope = scope

	return c
}

// Paginate responds with one page of results as a JSON:API document, with links and meta.page,
// or a 400 for query parameters the endpoint does not allow.
func (q *ApiQuery) Paginate(r *web.Request) *web.Response {
	run, err := q.run(r)
	if err != nil {
		return web.Fail(err)
	}
	query, err := run.builder()
	if err != nil {
		return web.Fail(err)
	}
	page, err := run.pageParameters()
	if err != nil {
		return web.Fail(err)
	}
	size, err := run.pageSize(page)
	if err != nil {
		return web.Fail(err)
	}
	var rows []map[string]any
	var links, meta *document.Object
	if q.offset {
		rows, links, meta, err = run.offsetPage(query, page, size)
	} else {
		rows, links, meta, err = run.cursorPage(query, page, size)
	}
	if err != nil {
		return web.Fail(err)
	}
	data, included, err := run.render(rows)
	if err != nil {
		return web.Fail(err)
	}
	doc := document.NewObject("data", data, "links", links, "meta", meta)
	if included != nil {
		doc.Set("included", included)
	}

	return jsonAPI(doc)
}

// Find responds with one record within the scope as a JSON:API document, a 404 not_found when
// there is no such record, or a 400 for query parameters the endpoint does not allow.
func (q *ApiQuery) Find(r *web.Request, id any) *web.Response {
	run, err := q.run(r)
	if err != nil {
		return web.Fail(err)
	}
	doc, err := run.find(id)
	if err != nil {
		return web.Fail(err)
	}

	return jsonAPI(doc)
}

// Document returns one record as the latest version's JSON:API document, with the given
// relationships in included, whatever the request asked for: the document a webhook event
// carries, as a PHP WebhookEvent's resource and $include make it. The request only lends the
// configuration. It fails with a not_found error when there is no such record.
func (q *ApiQuery) Document(r *web.Request, id any, includes ...string) (*document.Object, error) {
	state := stateOf(r)
	if state == nil {
		return nil, errors.New("fusionstack: ApiQuery needs the FusionStack middleware on the route")
	}
	latest := *state
	latest.version, latest.changes = nil, nil
	query := ""
	if len(includes) > 0 {
		query = "include=" + urlEncode(strings.Join(includes, ","))
	}
	run, err := q.newRun(r, &latest, query)
	if err != nil {
		return nil, err
	}

	return run.find(id)
}

func (run *run) find(id any) (*document.Object, error) {
	query, err := run.scoped()
	if err != nil {
		return nil, err
	}
	rows, err := selectRows(run.request, query.WhereEq(run.resource.table+"."+run.resource.key, scalar(id)).Limit(1))
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, NotFound()
	}
	data, included, err := run.render(rows)
	if err != nil {
		return nil, err
	}
	doc := document.NewObject("data", data[0])
	if included != nil {
		doc.Set("included", included)
	}

	return doc, nil
}

func jsonAPI(doc any) *web.Response {
	return web.JSON(doc).WithHeader("Content-Type", ContentType)
}

// selectRows runs a query and returns its rows as maps of column to value.
func selectRows(ctx context.Context, query *db.Query) ([]map[string]any, error) {
	sql, args, err := query.ToSQL(ctx)
	if err != nil {
		return nil, err
	}
	result, err := db.From(ctx).QueryContext(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer result.Close()
	columns, err := result.Columns()
	if err != nil {
		return nil, err
	}
	var rows []map[string]any
	for result.Next() {
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := result.Scan(pointers...); err != nil {
			return nil, err
		}
		row := make(map[string]any, len(columns))
		for i, column := range columns {
			if bytes, ok := values[i].([]byte); ok {
				values[i] = string(bytes)
			}
			row[column] = values[i]
		}
		rows = append(rows, row)
	}

	return rows, result.Err()
}

func queryError(code Code, parameter, detail string) error {
	return NewError(code, detail).Parameter(parameter)
}

func available(options []string) string {
	if len(options) == 0 {
		return " None are available."
	}

	return " Available: " + strings.Join(options, ", ") + "."
}

// run is one request's run of a query: the query string, translated to the latest names, and the
// state for naming things back in the client's version.
type run struct {
	query    *ApiQuery
	request  *web.Request
	state    *requestState
	config   *Config
	resource *Resource
	// parameters is the query string in the latest version's names.
	parameters *document.Object
	// client is the query string as the client sent it, for page links.
	client *document.Object
}

func (q *ApiQuery) run(r *web.Request) (*run, error) {
	state := stateOf(r)
	if state == nil {
		return nil, errors.New("fusionstack: ApiQuery needs the FusionStack middleware on the route")
	}

	return q.newRun(r, state, r.URL.RawQuery)
}

// newRun reads the query parameters from rawQuery, for the version in state.
func (q *ApiQuery) newRun(r *web.Request, state *requestState, rawQuery string) (*run, error) {
	resource := state.stack.config.resource(q.kind)
	if resource == nil {
		return nil, fmt.Errorf("fusionstack: resource type [%s] is not in Config.Resources", q.kind)
	}
	run := &run{
		query:      q,
		request:    r,
		state:      state,
		config:     &state.stack.config,
		resource:   resource,
		parameters: parseQuery(rawQuery),
		client:     parseQuery(rawQuery),
	}
	run.translate()

	return run, nil
}

// clientName returns the client's version's name for a type, or for one of its fields when
// field is not "".
func (run *run) clientName(kind, field string) string {
	if run.state.version != nil {
		kind, field = downgradeName(run.state.changes, run.state.route, kind, field)
	}

	return cmp.Or(field, kind)
}

// latestName returns the latest names for a type and a field, given the client's names.
func (run *run) latestName(kind, field string) (string, string) {
	if run.state.version == nil {
		return kind, field
	}

	return upgradeName(run.state.changes, run.state.route, kind, field)
}

func (run *run) latestField(kind, name string) string {
	_, field := run.latestName(kind, name)

	return cmp.Or(field, name)
}

// translate rewrites the query string from the client's version's names to the latest names.
func (run *run) translate() {
	if run.state.version == nil || len(run.state.changes) == 0 {
		return
	}
	kind := run.clientName(run.query.kind, "")
	parameters := run.parameters

	if fieldsets, ok := get[*document.Object](parameters, "fields"); ok {
		translated := &document.Object{}
		for _, member := range fieldsets.Members {
			latest, _ := run.latestName(member.Name, "")
			value := member.Value
			if list, ok := value.(string); ok {
				value = mapList(list, func(name string) string { return run.latestField(member.Name, name) })
			}
			translated.Set(latest, value)
		}
		parameters.Set("fields", translated)
	}
	if sort, ok := get[string](parameters, "sort"); ok {
		parameters.Set("sort", mapList(sort, func(entry string) string {
			if name, descending := strings.CutPrefix(entry, "-"); descending {
				return "-" + run.latestField(kind, name)
			}

			return run.latestField(kind, entry)
		}))
	}
	if filters, ok := get[*document.Object](parameters, "filter"); ok {
		translated := &document.Object{}
		for _, member := range filters.Members {
			translated.Set(run.latestField(kind, member.Name), member.Value)
		}
		parameters.Set("filter", translated)
	}
	if include, ok := get[string](parameters, "include"); ok {
		parameters.Set("include", mapList(include, func(path string) string { return run.translatePath(path, true) }))
	}
}

// translatePath returns an include path in the latest names (toLatest) or the client's names,
// one segment at a time, following relationships to learn each segment's type.
func (run *run) translatePath(path string, toLatest bool) string {
	kind := run.query.kind
	var translated, latest []string
	for segment := range strings.SplitSeq(path, ".") {
		if kind == "" {
			translated = append(translated, segment)

			continue
		}
		var name string
		if toLatest {
			name = run.latestField(run.clientName(kind, ""), segment)
		} else {
			name = run.clientName(kind, segment)
		}
		translated = append(translated, name)
		if toLatest {
			latest = append(latest, name)
		} else {
			latest = append(latest, segment)
		}
		next := ""
		if run.allowsInclude(strings.Join(latest, ".")) {
			if resource := run.config.resource(kind); resource != nil {
				if relationship, ok := resource.relationship(latest[len(latest)-1]); ok {
					next = relationship.Related
				}
			}
		}
		kind = next
	}

	return strings.Join(translated, ".")
}

func (run *run) allowsInclude(path string) bool {
	return slices.ContainsFunc(run.query.includes, func(allowed string) bool {
		return allowed == path || strings.HasPrefix(allowed, path+".")
	})
}

func (run *run) scoped() (*db.Query, error) {
	if err := run.validateFieldsets(); err != nil {
		return nil, err
	}
	if err := run.validateIncludes(); err != nil {
		return nil, err
	}
	query := db.Table(run.resource.table)
	if run.query.scope != nil {
		query = run.query.scope(query, run.request)
	}

	return query, nil
}

func (run *run) builder() (*db.Query, error) {
	query, err := run.scoped()
	if err != nil {
		return nil, err
	}
	if query, err = run.applyFilters(query); err != nil {
		return nil, err
	}
	// Checked here so a bad sort fails before any query runs; pages order the query themselves.
	if _, err := run.sortColumns(); err != nil {
		return nil, err
	}

	return query, nil
}

func (run *run) validateIncludes() error {
	value, present := run.parameters.Get("include")
	include, isText := value.(string)
	switch {
	case !present || value == nil:
		return nil
	case !isText:
		return queryError(CodeInvalidInclude, "include", "Use include=a,b.c.")
	}
	maxDepth := run.config.MaxIncludeDepth
	for path := range strings.SplitSeq(include, ",") {
		path = strings.TrimSpace(path)
		if strings.Count(path, ".") >= maxDepth {
			return queryError(CodeInvalidInclude, "include", fmt.Sprintf("[%s] is nested more than %d levels deep.", run.translatePath(path, false), maxDepth))
		}
		if path == "" || !run.allowsInclude(path) {
			var options []string
			for _, allowed := range run.query.includes {
				options = append(options, run.translatePath(allowed, false))
			}

			return queryError(CodeInvalidInclude, "include", fmt.Sprintf("[%s] cannot be included.%s", run.translatePath(path, false), available(options)))
		}
	}

	return nil
}

func (run *run) validateFieldsets() error {
	value, present := run.parameters.Get("fields")
	if !present {
		return nil
	}
	fieldsets, ok := value.(*document.Object)
	if !ok {
		return queryError(CodeInvalidFieldset, "fields", "Use fields[type]=a,b.")
	}
	for _, member := range fieldsets.Members {
		clientKind := run.clientName(member.Name, "")
		parameter := "fields[" + clientKind + "]"
		i := slices.IndexFunc(run.query.fields, func(set fieldset) bool { return set.kind == member.Name })
		if i < 0 {
			var options []string
			for _, set := range run.query.fields {
				options = append(options, run.clientName(set.kind, ""))
			}

			return queryError(CodeInvalidFieldset, parameter, fmt.Sprintf("[%s] has no fields to select.%s", clientKind, available(options)))
		}
		list, ok := member.Value.(string)
		if !ok {
			return queryError(CodeInvalidFieldset, parameter, "Use fields[type]=a,b.")
		}
		allowed := run.query.fields[i].fields
		for field := range strings.SplitSeq(list, ",") {
			if field == "" || slices.Contains(allowed, field) {
				continue
			}
			var options []string
			for _, name := range allowed {
				options = append(options, run.clientName(member.Name, name))
			}

			return queryError(CodeInvalidFieldset, parameter, fmt.Sprintf("[%s] is not a field of %s.%s", run.clientName(member.Name, field), clientKind, available(options)))
		}
	}

	return nil
}

func (run *run) applyFilters(query *db.Query) (*db.Query, error) {
	value, present := run.parameters.Get("filter")
	if !present {
		return query, nil
	}
	filters, ok := value.(*document.Object)
	if !ok {
		return nil, queryError(CodeInvalidFilter, "filter", "Use filter[name]=value.")
	}
	kind := run.query.kind
	for _, member := range filters.Members {
		clientName := run.clientName(kind, member.Name)
		i := slices.IndexFunc(run.query.filters, func(f filter) bool { return f.name == member.Name })
		if i < 0 {
			var options []string
			for _, f := range run.query.filters {
				options = append(options, run.clientName(kind, f.name))
			}

			return nil, queryError(CodeInvalidFilter, "filter["+clientName+"]", fmt.Sprintf("[%s] is not a filter.%s", clientName, available(options)))
		}
		f := run.query.filters[i]
		type condition struct {
			operator, parameter string
			value               any
		}
		var conditions []condition
		if nested, ok := member.Value.(*document.Object); ok {
			for _, c := range nested.Members {
				conditions = append(conditions, condition{c.Name, "filter[" + clientName + "][" + c.Name + "]", c.Value})
			}
		} else {
			conditions = []condition{{"eq", "filter[" + clientName + "]", member.Value}}
		}
		for _, c := range conditions {
			if !slices.Contains(f.operators, c.operator) {
				return nil, queryError(CodeInvalidFilter, c.parameter, fmt.Sprintf("[%s] does not support [%s].%s", clientName, c.operator, available(f.operators)))
			}
			text, ok := c.value.(string)
			if !ok {
				return nil, queryError(CodeInvalidFilter, c.parameter, "Filter values must be strings.")
			}
			if f.apply != nil {
				query = f.apply(query, c.operator, text)

				continue
			}
			column := run.resource.table + "." + member.Name
			switch c.operator {
			case "in":
				query = query.WhereIn(column, strings.Split(text, ","))
			case "ne":
				query = query.WhereNe(column, text)
			case "gt":
				query = query.WhereGt(column, text)
			case "gte":
				query = query.WhereGe(column, text)
			case "lt":
				query = query.WhereLt(column, text)
			case "lte":
				query = query.WhereLe(column, text)
			default:
				query = query.WhereEq(column, text)
			}
		}
	}

	return query, nil
}

type sortColumn struct {
	column     string
	descending bool
}

// sortColumns returns the sort columns and whether each is descending, with the key last to
// break ties.
func (run *run) sortColumns() ([]sortColumn, error) {
	value, present := run.parameters.Get("sort")
	sort, isText := value.(string)
	requested := present && value != nil
	if requested && !isText {
		return nil, queryError(CodeInvalidSort, "sort", "Use sort=a,-b.")
	}
	if !requested {
		sort = run.query.defaultSort
	}
	var columns []sortColumn
	descending := false
	for field := range strings.SplitSeq(sort, ",") {
		if field == "" {
			continue
		}
		var column string
		column, descending = strings.CutPrefix(field, "-")
		if requested && !slices.Contains(run.query.sorts, column) {
			kind := run.query.kind
			var options []string
			for _, name := range run.query.sorts {
				options = append(options, run.clientName(kind, name))
			}

			return nil, queryError(CodeInvalidSort, "sort", fmt.Sprintf("Results cannot be sorted by [%s].%s", run.clientName(kind, column), available(options)))
		}
		columns = append(columns, sortColumn{column, descending})
	}
	// Cursor pagination needs a unique order, so the key breaks ties.
	if !slices.ContainsFunc(columns, func(c sortColumn) bool { return c.column == run.resource.key }) {
		columns = append(columns, sortColumn{run.resource.key, descending})
	}

	return columns, nil
}

func (run *run) pageParameters() (*document.Object, error) {
	value, present := run.parameters.Get("page")
	if !present {
		return &document.Object{}, nil
	}
	page, ok := value.(*document.Object)
	if !ok {
		rest := "page[after] or page[before]."
		if run.query.offset {
			rest = "page[number]."
		}

		return nil, queryError(CodeInvalidPage, "page", "Use page[size] and "+rest)
	}
	allowed := []string{"size", "after", "before"}
	if run.query.offset {
		allowed = []string{"size", "number"}
	}
	for _, member := range page.Members {
		if !slices.Contains(allowed, member.Name) {
			return nil, queryError(CodeInvalidPage, "page["+member.Name+"]", fmt.Sprintf("[%s] is not a page parameter here.%s", member.Name, available(allowed)))
		}
	}

	return page, nil
}

// wholeNumber parses a page parameter that must be digits only.
func wholeNumber(value any) (int, bool) {
	text, ok := value.(string)
	if !ok || text == "" || strings.Trim(text, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.Atoi(text)

	return n, err == nil
}

func (run *run) pageSize(page *document.Object) (int, error) {
	value, present := page.Get("size")
	if !present {
		return run.config.PageSize, nil
	}
	maxSize := run.config.MaxPageSize
	if size, ok := wholeNumber(value); ok && size >= 1 && size <= maxSize {
		return size, nil
	}

	return 0, queryError(CodeInvalidPage, "page[size]", fmt.Sprintf("The page size must be a whole number from 1 to %d.", maxSize))
}

func (run *run) ordered(query *db.Query, reverse bool) (*db.Query, error) {
	columns, err := run.sortColumns()
	if err != nil {
		return nil, err
	}
	for _, c := range columns {
		column := run.resource.table + "." + c.column
		if c.descending != reverse {
			query = query.OrderByDesc(column)
		} else {
			query = query.OrderBy(column)
		}
	}

	return query, nil
}

func (run *run) offsetPage(query *db.Query, page *document.Object, size int) ([]map[string]any, *document.Object, *document.Object, error) {
	number := 1
	if value, present := page.Get("number"); present {
		n, ok := wholeNumber(value)
		if !ok || n < 1 {
			return nil, nil, nil, queryError(CodeInvalidPage, "page[number]", "The page number must be a whole number from 1.")
		}
		number = n
	}
	count := -1
	if run.query.total {
		n, err := query.Count(run.request)
		if err != nil {
			return nil, nil, nil, err
		}
		count = n
	}
	ordered, err := run.ordered(query, false)
	if err != nil {
		return nil, nil, nil, err
	}
	limit := size
	if count < 0 {
		limit++
	}
	rows, err := selectRows(run.request, ordered.Limit(limit).Offset((number-1)*size))
	if err != nil {
		return nil, nil, nil, err
	}
	lastPage := -1
	hasMore := len(rows) > size
	if count >= 0 {
		lastPage = max((count+size-1)/size, 1)
		hasMore = number < lastPage
	}
	rows = rows[:min(len(rows), size)]

	url := func(number int) string {
		return run.pageURL(document.NewObject("size", size, "number", number))
	}
	links := document.NewObject("first", url(1), "prev", nil, "next", nil)
	if number > 1 {
		links.Set("prev", url(number-1))
	}
	if hasMore {
		links.Set("next", url(number+1))
	}
	if lastPage >= 0 {
		links.Set("last", url(lastPage))
	}
	meta := document.NewObject("number", number, "size", size)
	if count >= 0 {
		meta.Set("total", count)
	}

	return rows, links, document.NewObject("page", meta), nil
}

func (run *run) cursorPage(query *db.Query, page *document.Object, size int) ([]map[string]any, *document.Object, *document.Object, error) {
	sorts, err := run.sortColumns()
	if err != nil {
		return nil, nil, nil, err
	}
	columns := make([]sortColumn, len(sorts))
	for i, c := range sorts {
		columns[i] = sortColumn{run.resource.table + "." + c.column, c.descending}
	}
	values, next, parameter, err := cursorOf(page)
	if err != nil {
		return nil, nil, nil, err
	}
	backwards := values != nil && !next
	if values != nil {
		for _, c := range columns {
			if _, ok := values.Get(c.column); !ok {
				return nil, nil, nil, queryError(CodeInvalidPage, parameter, "The cursor does not match this sort. Start again from the first page.")
			}
		}
		query = query.WhereGroup(func(q *db.Query) *db.Query { return cursorCondition(q, columns, values, backwards) })
	}
	ordered, err := run.ordered(query, backwards)
	if err != nil {
		return nil, nil, nil, err
	}
	rows, err := selectRows(run.request, ordered.Limit(size+1))
	if err != nil {
		return nil, nil, nil, err
	}
	hasMore := len(rows) > size
	rows = rows[:min(len(rows), size)]
	if backwards {
		slices.Reverse(rows)
	}

	encode := func(row map[string]any, next bool) string {
		cursor := &document.Object{}
		for _, c := range columns {
			name := c.column[strings.LastIndexByte(c.column, '.')+1:]
			value := row[name]
			if moment, ok := value.(time.Time); ok {
				value = moment.UTC().Format(cursorTime)
			}
			cursor.Set(c.column, value)
		}
		cursor.Set("_pointsToNextItems", next)
		body, _ := document.Encode(cursor)

		return base64.RawURLEncoding.EncodeToString(body)
	}
	links := document.NewObject("first", run.pageURL(document.NewObject("size", size)), "prev", nil, "next", nil)
	if len(rows) > 0 {
		// Going back from the first page, or forward from the last, leads nowhere.
		if values != nil && (next || hasMore) {
			links.Set("prev", run.pageURL(document.NewObject("size", size, "before", encode(rows[0], false))))
		}
		if hasMore || backwards {
			links.Set("next", run.pageURL(document.NewObject("size", size, "after", encode(rows[len(rows)-1], true))))
		}
	}

	return rows, links, document.NewObject("page", document.NewObject("size", size)), nil
}

// cursorOf returns the decoded cursor from page[after] or page[before], whether it points to the
// next items, and its parameter. The values are nil without a cursor.
func cursorOf(page *document.Object) (*document.Object, bool, string, error) {
	if page.Has("after") && page.Has("before") {
		return nil, false, "", queryError(CodeInvalidPage, "page[before]", "Use page[after] or page[before], not both.")
	}
	for _, c := range []struct {
		key, parameter string
		next           bool
	}{{"after", "page[after]", true}, {"before", "page[before]", false}} {
		value, ok := page.Get(c.key)
		if !ok {
			continue
		}
		text, _ := value.(string)
		decoded, ok := decodeCursor(text)
		if !ok {
			return nil, false, "", queryError(CodeInvalidPage, c.parameter, "The cursor is not valid. Use the links from a previous response.")
		}

		return decoded, c.next, c.parameter, nil
	}

	return nil, false, "", nil
}

// decodeCursor reads a cursor as Laravel encodes them: base64 JSON, with - and _ for + and / and
// no padding.
func decodeCursor(encoded string) (*document.Object, bool) {
	body, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(encoded, "="))
	if err != nil {
		return nil, false
	}
	decoded, err := document.Decode(body)
	cursor, ok := decoded.(*document.Object)
	if err != nil || !ok {
		return nil, false
	}
	cursor.Delete("_pointsToNextItems")

	return cursor, true
}

// cursorCondition adds the condition for rows after (or before) the cursor's values, in the sort
// order: for sorts a, b, a > x or (a = x and b > y), with each comparison flipped for descending
// columns and for cursors pointing back.
func cursorCondition(q *db.Query, columns []sortColumn, values *document.Object, backwards bool) *db.Query {
	c := columns[0]
	value, _ := values.Get(c.column)
	value = bindable(value)
	operator := "<"
	if c.descending == backwards {
		operator = ">"
	}
	q = q.Where(c.column, operator, value)
	if len(columns) == 1 {
		return q
	}

	return q.OrWhereGroup(func(g *db.Query) *db.Query {
		return g.WhereEq(c.column, value).WhereGroup(func(h *db.Query) *db.Query {
			return cursorCondition(h, columns[1:], values, backwards)
		})
	})
}

// cursorTime is how cursors carry times: in UTC, as Laravel writes them to SQLite and as the
// PHP package's cursors carry them.
const cursorTime = "2006-01-02 15:04:05.999999999"

// bindable returns a cursor value as a query binding: integers as integers, so they compare as
// numbers, and times as times, so Laravel binds them in the database's own format.
func bindable(value any) any {
	if text, ok := value.(string); ok {
		if moment, err := time.Parse(cursorTime, text); err == nil {
			return moment
		}

		return text
	}
	if number, ok := value.(interface{ String() string }); ok {
		text := number.String()
		if n, err := strconv.ParseInt(text, 10, 64); err == nil {
			return n
		}
		if n, err := strconv.ParseFloat(text, 64); err == nil {
			return n
		}

		return text
	}

	return value
}

// pageURL returns a link to another page: the client's own query string, with its page
// parameters replaced.
func (run *run) pageURL(page *document.Object) string {
	parameters := &document.Object{}
	for _, member := range run.client.Members {
		if member.Name != "page" {
			parameters.Set(member.Name, member.Value)
		}
	}
	parameters.Set("page", page)

	return run.request.Root() + run.request.URL.Path + "?" + buildQuery(parameters)
}

type resourceKey struct{ kind, id string }

// render returns the resource objects for the rows, and the included member when the request
// includes relationships.
func (run *run) render(rows []map[string]any) ([]any, []any, error) {
	fieldsets := map[string][]string{}
	if value, ok := get[*document.Object](run.parameters, "fields"); ok {
		for _, member := range value.Members {
			if list, ok := member.Value.(string); ok {
				fieldsets[member.Name] = strings.Split(list, ",")
			}
		}
	}
	var paths []string
	if include, ok := get[string](run.parameters, "include"); ok {
		for path := range strings.SplitSeq(include, ",") {
			if path = strings.TrimSpace(path); path != "" && !slices.Contains(paths, path) {
				paths = append(paths, path)
			}
		}
	}

	root := run.resource
	dataKeys := make([]resourceKey, len(rows))
	records := map[resourceKey]map[string]any{}
	for i, row := range rows {
		dataKeys[i] = resourceKey{root.kind, idOf(row, root.key)}
		records[dataKeys[i]] = row
	}
	linkage := map[resourceKey]*document.Object{}
	var included []resourceKey

	for _, path := range paths {
		frontier := slices.Clone(dataKeys)
		kind := root.kind
		for segment := range strings.SplitSeq(path, ".") {
			resource := run.config.resource(kind)
			if resource == nil {
				break
			}
			relationship, ok := resource.relationship(segment)
			if !ok {
				break
			}
			related := run.config.resource(relationship.Related)
			if related == nil {
				break
			}
			var next []resourceKey
			link := func(key resourceKey, data any) {
				if linkage[key] == nil {
					linkage[key] = &document.Object{}
				}
				linkage[key].Set(segment, document.NewObject("data", data))
			}
			if relationship.Many {
				var ids []string
				for _, key := range frontier {
					ids = appendUnique(ids, key.id)
				}
				found, err := load(run.request, related, relationship.ForeignKey, ids)
				if err != nil {
					return nil, nil, err
				}
				for _, key := range frontier {
					data := []any{}
					for _, row := range found {
						if scalar(row[relationship.ForeignKey]) != key.id {
							continue
						}
						relatedKey := resourceKey{related.kind, idOf(row, related.key)}
						if _, ok := records[relatedKey]; !ok {
							records[relatedKey] = row
						}
						next = append(next, relatedKey)
						data = append(data, document.NewObject("id", relatedKey.id, "type", relatedKey.kind))
					}
					link(key, data)
				}
			} else {
				var ids []string
				for _, key := range frontier {
					if value := records[key][relationship.ForeignKey]; value != nil {
						ids = appendUnique(ids, scalar(value))
					}
				}
				found, err := load(run.request, related, related.key, ids)
				if err != nil {
					return nil, nil, err
				}
				for _, key := range frontier {
					var data any
					if value := records[key][relationship.ForeignKey]; value != nil {
						target := scalar(value)
						for _, row := range found {
							if idOf(row, related.key) != target {
								continue
							}
							relatedKey := resourceKey{related.kind, target}
							if _, ok := records[relatedKey]; !ok {
								records[relatedKey] = row
							}
							next = append(next, relatedKey)
							data = document.NewObject("id", relatedKey.id, "type", relatedKey.kind)

							break
						}
					}
					link(key, data)
				}
			}
			for _, key := range next {
				if !slices.Contains(included, key) && !slices.Contains(dataKeys, key) {
					included = append(included, key)
				}
			}
			frontier = nil
			for _, key := range next {
				frontier = appendUnique(frontier, key)
			}
			kind = related.kind
		}
	}

	object := func(key resourceKey) any {
		return run.config.resource(key.kind).object(records[key], fieldsets[key.kind], linkage[key])
	}
	data := make([]any, 0, len(dataKeys))
	for _, key := range dataKeys {
		data = append(data, object(key))
	}
	if len(paths) == 0 {
		return data, nil, nil
	}
	includedObjects := make([]any, 0, len(included))
	for _, key := range included {
		includedObjects = append(includedObjects, object(key))
	}

	return data, includedObjects, nil
}

// load returns the rows of resource whose column is one of values, by key.
func load(ctx context.Context, resource *Resource, column string, values []string) ([]map[string]any, error) {
	if len(values) == 0 {
		return nil, nil
	}

	return selectRows(ctx, db.Table(resource.table).WhereIn(column, values).OrderBy(resource.key))
}

func appendUnique[T comparable](items []T, item T) []T {
	if slices.Contains(items, item) {
		return items
	}

	return append(items, item)
}

// get returns a parameter when it has the type T.
func get[T any](parameters *document.Object, name string) (T, bool) {
	value, _ := parameters.Get(name)
	typed, ok := value.(T)

	return typed, ok
}

// mapList maps each entry of a comma-separated list, keeping empty entries for validation to
// reject.
func mapList(list string, mapEntry func(string) string) string {
	entries := strings.Split(list, ",")
	for i, entry := range entries {
		if entry != "" {
			entries[i] = mapEntry(entry)
		}
	}

	return strings.Join(entries, ",")
}
