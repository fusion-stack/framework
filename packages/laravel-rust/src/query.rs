//! JSON:API queries: `include`, `fields`, `filter`, `sort` and `page`, as the PHP package's
//! `ApiQuery` reads them. Anything an endpoint does not list is rejected with a 400 naming the
//! query parameter. Clients on an older version use that version's names; version changes
//! translate them, so the lists here use the latest names.
//!
//! ```no_run
//! use fusion_stack::query::{ApiQuery, Pagination};
//! use laravel::prelude::*;
//!
//! fn orders() -> ApiQuery {
//!     ApiQuery::new("orders")
//!         .includes(["customer"])
//!         .fields("orders", ["reference", "status", "customer"])
//!         .filter("status", ["eq", "in"])
//!         .sorts(["created_at", "reference"])
//!         .default_sort("-created_at")
//! }
//!
//! async fn index(request: Request) -> laravel::Result<Response> {
//!     orders().paginate(&request).await
//! }
//! ```

use std::collections::HashMap;
use std::sync::Arc;

use base64::Engine as _;
use base64::engine::general_purpose::{STANDARD, URL_SAFE_NO_PAD};
use laravel::db::{self, AnyRow, Builder, FromRow, col};
use laravel::http::{Request, Response};
use serde_json::{Map, Value, json};

use crate::errors::{ApiError, ApiErrorCode};
use crate::resources::{Link, Resource, id_of};
use crate::{Context, query_string};

/// A filter written in code, such as a search across columns. It gets the query, the operator
/// and the value, and returns the query with its condition added.
pub type FilterFn = Arc<dyn Fn(Builder, &str, &str) -> Builder + Send + Sync>;

/// Restricts a query to the records the caller may see, such as by account. It runs before
/// filters, sorts and pagination, so no query parameter can reach past it.
pub type ScopeFn = Arc<dyn Fn(Builder, &Request) -> Builder + Send + Sync>;

/// How results are paginated.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Default)]
pub enum Pagination {
    /// `page[size]`, `page[after]` and `page[before]`.
    #[default]
    Cursor,
    /// `page[size]` and `page[number]`. With `total`, responses count every result, which costs a
    /// query, and add a `last` link.
    Offset {
        /// Whether to count the total.
        total: bool,
    },
}

#[derive(Clone)]
pub(crate) struct Filter {
    pub(crate) name: String,
    pub(crate) operators: Vec<String>,
    apply: Option<FilterFn>,
}

const OPERATORS: [&str; 7] = ["eq", "ne", "gt", "gte", "lt", "lte", "in"];

/// The query behind a JSON:API endpoint: what clients may include, select, filter and sort by,
/// and how results are paginated.
#[derive(Clone)]
pub struct ApiQuery {
    pub(crate) kind: String,
    pub(crate) includes: Vec<String>,
    pub(crate) fields: Vec<(String, Vec<String>)>,
    pub(crate) filters: Vec<Filter>,
    pub(crate) sorts: Vec<String>,
    pub(crate) default_sort: String,
    pub(crate) pagination: Pagination,
    /// What each filter does, for the OpenAPI document.
    pub(crate) descriptions: Vec<(String, String)>,
    scope: Option<ScopeFn>,
}

impl ApiQuery {
    /// A query for the resource type, which must be registered with
    /// [`Config::resource`](crate::Config::resource).
    #[must_use]
    pub fn new(kind: &str) -> Self {
        Self {
            kind: kind.to_owned(),
            includes: Vec::new(),
            fields: Vec::new(),
            filters: Vec::new(),
            sorts: Vec::new(),
            default_sort: String::new(),
            pagination: Pagination::Cursor,
            descriptions: Vec::new(),
            scope: None,
        }
    }

    /// Relationship paths clients may include, such as `customer` or `customer.orders`. Listing a
    /// nested path allows its parents too.
    #[must_use]
    pub fn includes<I: IntoIterator<Item = S>, S: Into<String>>(mut self, paths: I) -> Self {
        self.includes.extend(paths.into_iter().map(Into::into));
        self
    }

    /// The fields clients may select with `fields[type]=a,b`, for one resource type.
    #[must_use]
    pub fn fields<I: IntoIterator<Item = S>, S: Into<String>>(
        mut self,
        kind: &str,
        fields: I,
    ) -> Self {
        self.fields.push((
            kind.to_owned(),
            fields.into_iter().map(Into::into).collect(),
        ));
        self
    }

    /// A column filter with the operators it allows: `eq`, `ne`, `gt`, `gte`, `lt`, `lte` and
    /// `in`. `filter[status]=paid` uses `eq`; `filter[total][gte]=100` names the operator.
    ///
    /// # Panics
    ///
    /// When an operator is not one of those.
    #[must_use]
    pub fn filter<I: IntoIterator<Item = S>, S: Into<String>>(
        mut self,
        name: &str,
        operators: I,
    ) -> Self {
        let operators: Vec<String> = operators.into_iter().map(Into::into).collect();
        if let Some(unknown) = operators
            .iter()
            .find(|operator| !OPERATORS.contains(&operator.as_str()))
        {
            panic!("Filter [{name}] lists unknown operator [{unknown}].");
        }
        self.filters.push(Filter {
            name: name.to_owned(),
            operators,
            apply: None,
        });
        self
    }

    /// A filter written in code, such as a search across columns, with the operators it accepts.
    #[must_use]
    pub fn filter_with<I, S, F>(mut self, name: &str, operators: I, apply: F) -> Self
    where
        I: IntoIterator<Item = S>,
        S: Into<String>,
        F: Fn(Builder, &str, &str) -> Builder + Send + Sync + 'static,
    {
        self.filters.push(Filter {
            name: name.to_owned(),
            operators: operators.into_iter().map(Into::into).collect(),
            apply: Some(Arc::new(apply)),
        });
        self
    }

    /// Describes a filter for the OpenAPI document, such as what `search` matches.
    #[must_use]
    pub fn describe(mut self, filter: &str, text: &str) -> Self {
        self.descriptions.retain(|(name, _)| name != filter);
        self.descriptions.push((filter.to_owned(), text.to_owned()));
        self
    }

    /// Columns clients may sort by with `sort=-created_at,name`.
    #[must_use]
    pub fn sorts<I: IntoIterator<Item = S>, S: Into<String>>(mut self, columns: I) -> Self {
        self.sorts.extend(columns.into_iter().map(Into::into));
        self
    }

    /// The sort when the request has none, such as `-created_at`. Without one, results are sorted
    /// by key.
    #[must_use]
    pub fn default_sort(mut self, sort: &str) -> Self {
        sort.clone_into(&mut self.default_sort);
        self
    }

    /// How results are paginated. Cursor pagination by default.
    #[must_use]
    pub const fn pagination(mut self, pagination: Pagination) -> Self {
        self.pagination = pagination;
        self
    }

    /// Restricts the query to the records the caller may see.
    #[must_use]
    pub fn scope(
        mut self,
        scope: impl Fn(Builder, &Request) -> Builder + Send + Sync + 'static,
    ) -> Self {
        self.scope = Some(Arc::new(scope));
        self
    }

    /// One page of results as a JSON:API document, with `links` and `meta.page`.
    ///
    /// # Errors
    ///
    /// A 400 for query parameters the endpoint does not allow, or a database error.
    pub async fn paginate(&self, request: &Request) -> laravel::Result<Response> {
        let run = Run::new(self, request)?;
        let builder = run.builder()?;
        let page = run.page_parameters()?;
        let size = run.page_size(&page)?;
        let (rows, links, meta) = match self.pagination {
            Pagination::Offset { total } => run.offset_page(builder, &page, size, total).await?,
            Pagination::Cursor => run.cursor_page(builder, &page, size).await?,
        };
        let mut document = Map::new();
        let (data, included) = run.render(rows).await?;
        document.insert("data".into(), Value::Array(data));
        document.insert("links".into(), links);
        document.insert("meta".into(), meta);
        if let Some(included) = included {
            document.insert("included".into(), included);
        }
        Ok(json_api(Value::Object(document)))
    }

    /// One record within the scope, as a JSON:API document.
    ///
    /// # Errors
    ///
    /// A 404 `not_found` when there is no such record, a 400 for query parameters the endpoint
    /// does not allow, or a database error.
    pub async fn find(&self, request: &Request, id: impl ToString) -> laravel::Result<Response> {
        let run = Run::new(self, request)?;
        let builder = run.scoped()?;
        let rows: Vec<Row> = builder
            .filter(col(qualified(&run.resource.table, &run.resource.key)).eq(id.to_string()))
            .limit(1)
            .get()
            .await?;
        let Some(row) = rows.into_iter().next() else {
            return Err(ApiError::not_found().into_error());
        };
        let (mut data, included) = run.render(vec![row.0]).await?;
        let mut document = Map::new();
        document.insert("data".into(), data.pop().unwrap_or(Value::Null));
        if let Some(included) = included {
            document.insert("included".into(), included);
        }
        Ok(json_api(Value::Object(document)))
    }
}

impl ApiQuery {
    /// One record as the latest version's JSON:API document, with the given relationships in
    /// `included`, whatever the request asked for: the document a webhook event carries, as a PHP
    /// `WebhookEvent`'s resource and `$include` make it. `request` only lends the configuration.
    ///
    /// # Errors
    ///
    /// A 404 `not_found` when there is no such record, or a database error.
    pub async fn document(
        &self,
        request: &Request,
        id: impl ToString,
        includes: &[&str],
    ) -> laravel::Result<Value> {
        let mut context = request.extension::<Context>().cloned().ok_or_else(|| {
            laravel::Error::msg("ApiQuery needs the FusionStack middleware on the route.")
        })?;
        context.version = None;
        let uri = if includes.is_empty() {
            "/".to_owned()
        } else {
            format!("/?include={}", query_string::encode(&includes.join(",")))
        };
        let mut http = laravel::axum::http::Request::new(laravel::axum::body::Body::empty());
        *http.uri_mut() = uri
            .parse()
            .map_err(|error: laravel::axum::http::uri::InvalidUri| {
                laravel::Error::msg(error.to_string())
            })?;
        let mut latest = Request::from_http(http);
        latest.extensions_mut().insert(context);
        let response = self.find(&latest, id).await?.into_http();
        let bytes = laravel::axum::body::to_bytes(response.into_body(), usize::MAX)
            .await
            .map_err(|error| laravel::Error::msg(error.to_string()))?;
        serde_json::from_slice(&bytes).map_err(|error| laravel::Error::msg(error.to_string()))
    }
}

pub(crate) fn json_api(document: Value) -> Response {
    let body = serde_json::to_vec(&document).unwrap_or_default();
    let mut http = laravel::axum::http::Response::new(laravel::axum::body::Body::from(body));
    http.headers_mut().insert(
        laravel::http::header::CONTENT_TYPE,
        laravel::http::HeaderValue::from_static(crate::errors::CONTENT_TYPE),
    );
    Response::from_http(http)
}

/// A row as a JSON object, whatever its columns.
pub(crate) struct Row(pub(crate) Map<String, Value>);

impl FromRow for Row {
    fn from_row(row: &AnyRow) -> laravel::Result<Self> {
        let mut map = Map::new();
        for name in row.column_names() {
            let value = if let Ok(value) = row.try_get::<Option<i64>>(name) {
                value.map_or(Value::Null, Value::from)
            } else if let Ok(value) = row.try_get::<Option<f64>>(name) {
                value.map_or(Value::Null, Value::from)
            } else if let Ok(value) = row.try_get::<Option<String>>(name) {
                value.map_or(Value::Null, Value::String)
            } else if let Ok(value) = row.try_get::<Option<bool>>(name) {
                value.map_or(Value::Null, Value::Bool)
            } else {
                Value::Null
            };
            map.insert(name.to_owned(), value);
        }
        Ok(Self(map))
    }
}

fn qualified(table: &str, column: &str) -> String {
    format!("{table}.{column}")
}

fn error(code: ApiErrorCode, parameter: &str, detail: impl Into<String>) -> laravel::Error {
    ApiError::new(code, detail)
        .parameter(parameter)
        .into_error()
}

fn available(options: &[String]) -> String {
    if options.is_empty() {
        " None are available.".to_owned()
    } else {
        format!(" Available: {}.", options.join(", "))
    }
}

/// One request's run of a query: the query string, translated to the latest names, and the
/// context for naming things back in the client's version.
struct Run<'a> {
    query: &'a ApiQuery,
    request: &'a Request,
    context: Context,
    resource: Resource,
    /// The query string in the latest version's names. Empty values are null, as Laravel's
    /// ConvertEmptyStringsToNull makes them.
    parameters: Map<String, Value>,
    /// The query string as the client sent it, for page links.
    client: Map<String, Value>,
}

impl<'a> Run<'a> {
    fn new(query: &'a ApiQuery, request: &'a Request) -> laravel::Result<Self> {
        let context = request.extension::<Context>().cloned().ok_or_else(|| {
            laravel::Error::msg("ApiQuery needs the FusionStack middleware on the route.")
        })?;
        let resource = context
            .state
            .config
            .resource_named(&query.kind)
            .cloned()
            .ok_or_else(|| {
                laravel::Error::msg(format!("Resource type [{}] is not registered.", query.kind))
            })?;
        let client = nulls(query_string::parse(
            request.uri().query().unwrap_or_default(),
        ));
        let mut run = Self {
            query,
            request,
            context,
            resource,
            parameters: client.clone(),
            client,
        };
        run.translate();
        Ok(run)
    }

    fn resource(&self, kind: &str) -> Option<&Resource> {
        self.context.state.config.resource_named(kind)
    }

    /// The client's version's name for a type, or one of its fields.
    fn client_name(&self, kind: &str, field: Option<&str>) -> String {
        let Some((_, changes)) = &self.context.version else {
            return field.unwrap_or(kind).to_owned();
        };
        let (kind, field) =
            crate::versioning::downgrade_name(changes, &self.context.route, kind, field);
        field.unwrap_or(kind)
    }

    /// The latest names for a type and a field, given the client's names.
    fn latest_name(&self, kind: &str, field: Option<&str>) -> (String, Option<String>) {
        match &self.context.version {
            Some((_, changes)) => {
                crate::versioning::upgrade_name(changes, &self.context.route, kind, field)
            }
            None => (kind.to_owned(), field.map(str::to_owned)),
        }
    }

    /// Rewrites the query string from the client's version's names to the latest names.
    fn translate(&mut self) {
        if self
            .context
            .version
            .as_ref()
            .is_none_or(|(_, changes)| changes.is_empty())
        {
            return;
        }
        let kind = self.client_name(&self.query.kind, None);
        let field = |run: &Self, kind: &str, name: &str| {
            run.latest_name(kind, Some(name))
                .1
                .unwrap_or_else(|| name.to_owned())
        };
        let mut parameters = self.parameters.clone();

        if let Some(Value::Object(fieldsets)) = parameters.get("fields") {
            let mut translated = Map::new();
            for (fieldset_kind, fields) in fieldsets {
                let latest = self.latest_name(fieldset_kind, None).0;
                let fields = match fields {
                    Value::String(list) => {
                        Value::String(map_list(list, |name| field(self, fieldset_kind, name)))
                    }
                    other => other.clone(),
                };
                translated.insert(latest, fields);
            }
            parameters.insert("fields".into(), Value::Object(translated));
        }
        if let Some(Value::String(sort)) = parameters.get("sort") {
            let sort = map_list(sort, |entry| match entry.strip_prefix('-') {
                Some(name) => format!("-{}", field(self, &kind, name)),
                None => field(self, &kind, entry),
            });
            parameters.insert("sort".into(), Value::String(sort));
        }
        if let Some(Value::Object(filters)) = parameters.get("filter") {
            let filters = filters
                .iter()
                .map(|(name, value)| (field(self, &kind, name), value.clone()))
                .collect();
            parameters.insert("filter".into(), Value::Object(filters));
        }
        if let Some(Value::String(include)) = parameters.get("include") {
            let include = map_list(include, |path| self.translate_path(path, true));
            parameters.insert("include".into(), Value::String(include));
        }
        self.parameters = parameters;
    }

    /// An include path in the latest names (`to_latest`) or the client's names, one segment at a
    /// time, following relationships to learn each segment's type.
    fn translate_path(&self, path: &str, to_latest: bool) -> String {
        let mut kind = Some(self.query.kind.clone());
        let mut translated = Vec::new();
        let mut latest = Vec::new();
        for segment in path.split('.') {
            let Some(current) = kind.clone() else {
                translated.push(segment.to_owned());
                continue;
            };
            let name = if to_latest {
                let client_kind = self.client_name(&current, None);
                self.latest_name(&client_kind, Some(segment))
                    .1
                    .unwrap_or_else(|| segment.to_owned())
            } else {
                self.client_name(&current, Some(segment))
            };
            translated.push(name.clone());
            latest.push(if to_latest { name } else { segment.to_owned() });
            kind = self
                .allows_include(&latest.join("."))
                .then(|| self.resource(&current)?.relationship(latest.last()?))
                .flatten()
                .map(|relationship| relationship.related.clone());
        }
        translated.join(".")
    }

    fn allows_include(&self, path: &str) -> bool {
        self.query
            .includes
            .iter()
            .any(|allowed| allowed == path || allowed.starts_with(&format!("{path}.")))
    }

    fn scoped(&self) -> laravel::Result<Builder> {
        self.validate_fieldsets()?;
        self.validate_includes()?;
        let builder = db::table(self.resource.table.as_str());
        Ok(match &self.query.scope {
            Some(scope) => scope(builder, self.request),
            None => builder,
        })
    }

    fn builder(&self) -> laravel::Result<Builder> {
        let builder = self.scoped()?;
        let builder = self.apply_filters(builder)?;
        self.apply_sorts(builder)
    }

    fn validate_includes(&self) -> laravel::Result<()> {
        let include = match self.parameters.get("include") {
            None | Some(Value::Null) => return Ok(()),
            Some(Value::String(include)) if include.is_empty() => return Ok(()),
            Some(Value::String(include)) => include,
            Some(_) => {
                return Err(error(
                    ApiErrorCode::InvalidInclude,
                    "include",
                    "Use include=a,b.c.",
                ));
            }
        };
        let max_depth = self.context.state.config.max_include_depth;
        for path in include.split(',') {
            let path = path.trim();
            if path.matches('.').count() >= max_depth {
                return Err(error(
                    ApiErrorCode::InvalidInclude,
                    "include",
                    format!(
                        "[{}] is nested more than {max_depth} levels deep.",
                        self.translate_path(path, false)
                    ),
                ));
            }
            if path.is_empty() || !self.allows_include(path) {
                let options: Vec<String> = self
                    .query
                    .includes
                    .iter()
                    .map(|path| self.translate_path(path, false))
                    .collect();
                return Err(error(
                    ApiErrorCode::InvalidInclude,
                    "include",
                    format!(
                        "[{}] cannot be included.{}",
                        self.translate_path(path, false),
                        available(&options)
                    ),
                ));
            }
        }
        Ok(())
    }

    fn validate_fieldsets(&self) -> laravel::Result<()> {
        let fieldsets = match self.parameters.get("fields") {
            None => return Ok(()),
            Some(Value::Object(fieldsets)) => fieldsets,
            Some(_) => {
                return Err(error(
                    ApiErrorCode::InvalidFieldset,
                    "fields",
                    "Use fields[type]=a,b.",
                ));
            }
        };
        for (kind, fields) in fieldsets {
            let client_kind = self.client_name(kind, None);
            let parameter = format!("fields[{client_kind}]");
            let Some((_, allowed)) = self.query.fields.iter().find(|(name, _)| name == kind) else {
                let options: Vec<String> = self
                    .query
                    .fields
                    .iter()
                    .map(|(kind, _)| self.client_name(kind, None))
                    .collect();
                return Err(error(
                    ApiErrorCode::InvalidFieldset,
                    &parameter,
                    format!(
                        "[{client_kind}] has no fields to select.{}",
                        available(&options)
                    ),
                ));
            };
            let Value::String(fields) = fields else {
                return Err(error(
                    ApiErrorCode::InvalidFieldset,
                    &parameter,
                    "Use fields[type]=a,b.",
                ));
            };
            for field in fields.split(',').filter(|field| !field.is_empty()) {
                if !allowed.iter().any(|allowed| allowed == field) {
                    let options: Vec<String> = allowed
                        .iter()
                        .map(|name| self.client_name(kind, Some(name)))
                        .collect();
                    return Err(error(
                        ApiErrorCode::InvalidFieldset,
                        &parameter,
                        format!(
                            "[{}] is not a field of {client_kind}.{}",
                            self.client_name(kind, Some(field)),
                            available(&options)
                        ),
                    ));
                }
            }
        }
        Ok(())
    }

    fn apply_filters(&self, mut builder: Builder) -> laravel::Result<Builder> {
        let filters = match self.parameters.get("filter") {
            None => return Ok(builder),
            Some(Value::Object(filters)) => filters,
            Some(_) => {
                return Err(error(
                    ApiErrorCode::InvalidFilter,
                    "filter",
                    "Use filter[name]=value.",
                ));
            }
        };
        let kind = &self.query.kind;
        for (name, conditions) in filters {
            let client_name = self.client_name(kind, Some(name));
            let Some(filter) = self
                .query
                .filters
                .iter()
                .find(|filter| &filter.name == name)
            else {
                let options: Vec<String> = self
                    .query
                    .filters
                    .iter()
                    .map(|filter| self.client_name(kind, Some(&filter.name)))
                    .collect();
                return Err(error(
                    ApiErrorCode::InvalidFilter,
                    &format!("filter[{client_name}]"),
                    format!("[{client_name}] is not a filter.{}", available(&options)),
                ));
            };
            let pairs: Vec<(String, Value, String)> = match conditions {
                Value::Object(conditions) => conditions
                    .iter()
                    .map(|(operator, value)| {
                        (
                            operator.clone(),
                            value.clone(),
                            format!("filter[{client_name}][{operator}]"),
                        )
                    })
                    .collect(),
                value => vec![(
                    "eq".to_owned(),
                    value.clone(),
                    format!("filter[{client_name}]"),
                )],
            };
            for (operator, value, parameter) in pairs {
                if !filter.operators.iter().any(|allowed| allowed == &operator) {
                    return Err(error(
                        ApiErrorCode::InvalidFilter,
                        &parameter,
                        format!(
                            "[{client_name}] does not support [{operator}].{}",
                            available(&filter.operators)
                        ),
                    ));
                }
                let Value::String(value) = value else {
                    return Err(error(
                        ApiErrorCode::InvalidFilter,
                        &parameter,
                        "Filter values must be strings.",
                    ));
                };
                builder = match &filter.apply {
                    Some(apply) => apply(builder, &operator, &value),
                    None => {
                        let column = col(qualified(&self.resource.table, name));
                        builder.filter(match operator.as_str() {
                            "in" => column
                                .is_in(value.split(',').map(str::to_owned).collect::<Vec<_>>()),
                            "ne" => column.ne(value),
                            "gt" => column.gt(value),
                            "gte" => column.ge(value),
                            "lt" => column.lt(value),
                            "lte" => column.le(value),
                            _ => column.eq(value),
                        })
                    }
                };
            }
        }
        Ok(builder)
    }

    /// The sort columns and whether each is descending, with the key last to break ties.
    fn sort_columns(&self) -> laravel::Result<Vec<(String, bool)>> {
        let sort = match self.parameters.get("sort") {
            None | Some(Value::Null) => None,
            Some(Value::String(sort)) => Some(sort.as_str()),
            Some(_) => return Err(error(ApiErrorCode::InvalidSort, "sort", "Use sort=a,-b.")),
        };
        let mut columns = Vec::new();
        let mut descending = false;
        for field in sort
            .unwrap_or(&self.query.default_sort)
            .split(',')
            .filter(|field| !field.is_empty())
        {
            descending = field.starts_with('-');
            let column = field.trim_start_matches('-');
            if sort.is_some() && !self.query.sorts.iter().any(|allowed| allowed == column) {
                let kind = &self.query.kind;
                let options: Vec<String> = self
                    .query
                    .sorts
                    .iter()
                    .map(|name| self.client_name(kind, Some(name)))
                    .collect();
                return Err(error(
                    ApiErrorCode::InvalidSort,
                    "sort",
                    format!(
                        "Results cannot be sorted by [{}].{}",
                        self.client_name(kind, Some(column)),
                        available(&options)
                    ),
                ));
            }
            columns.push((column.to_owned(), descending));
        }
        // Cursor pagination needs a unique order, so the key breaks ties.
        if !columns
            .iter()
            .any(|(column, _)| column == &self.resource.key)
        {
            columns.push((self.resource.key.clone(), descending));
        }
        Ok(columns)
    }

    fn apply_sorts(&self, builder: Builder) -> laravel::Result<Builder> {
        // Checked here so a bad sort fails before any query runs; pages order the query themselves.
        self.sort_columns()?;
        Ok(builder)
    }

    fn page_parameters(&self) -> laravel::Result<Map<String, Value>> {
        let offset = matches!(self.query.pagination, Pagination::Offset { .. });
        let page = match self.parameters.get("page") {
            None => return Ok(Map::new()),
            Some(Value::Object(page)) => page.clone(),
            Some(_) => {
                return Err(error(
                    ApiErrorCode::InvalidPage,
                    "page",
                    format!(
                        "Use page[size] and {}",
                        if offset {
                            "page[number]."
                        } else {
                            "page[after] or page[before]."
                        }
                    ),
                ));
            }
        };
        let allowed: Vec<String> = if offset {
            vec!["size".into(), "number".into()]
        } else {
            vec!["size".into(), "after".into(), "before".into()]
        };
        for key in page.keys() {
            if !allowed.contains(key) {
                return Err(error(
                    ApiErrorCode::InvalidPage,
                    &format!("page[{key}]"),
                    format!(
                        "[{key}] is not a page parameter here.{}",
                        available(&allowed)
                    ),
                ));
            }
        }
        Ok(page)
    }

    fn page_size(&self, page: &Map<String, Value>) -> laravel::Result<u64> {
        let config = &self.context.state.config;
        let Some(size) = page.get("size") else {
            return Ok(config.page_size);
        };
        let max = config.max_page_size;
        match size {
            Value::String(size)
                if !size.is_empty() && size.bytes().all(|byte| byte.is_ascii_digit()) =>
            {
                match size.parse::<u64>() {
                    Ok(size) if (1..=max).contains(&size) => Ok(size),
                    _ => Err(error(
                        ApiErrorCode::InvalidPage,
                        "page[size]",
                        format!("The page size must be a whole number from 1 to {max}."),
                    )),
                }
            }
            _ => Err(error(
                ApiErrorCode::InvalidPage,
                "page[size]",
                format!("The page size must be a whole number from 1 to {max}."),
            )),
        }
    }

    fn ordered(&self, mut builder: Builder, reverse: bool) -> laravel::Result<Builder> {
        for (column, descending) in self.sort_columns()? {
            let column = col(qualified(&self.resource.table, &column));
            builder = builder.order_by(if descending != reverse {
                column.desc()
            } else {
                column.asc()
            });
        }
        Ok(builder)
    }

    async fn offset_page(
        &self,
        builder: Builder,
        page: &Map<String, Value>,
        size: u64,
        total: bool,
    ) -> laravel::Result<(Vec<Map<String, Value>>, Value, Value)> {
        let number = match page.get("number") {
            None => 1,
            Some(Value::String(number))
                if !number.is_empty() && number.bytes().all(|byte| byte.is_ascii_digit()) =>
            {
                number
                    .parse::<u64>()
                    .ok()
                    .filter(|number| *number >= 1)
                    .ok_or_else(|| {
                        error(
                            ApiErrorCode::InvalidPage,
                            "page[number]",
                            "The page number must be a whole number from 1.",
                        )
                    })?
            }
            Some(_) => {
                return Err(error(
                    ApiErrorCode::InvalidPage,
                    "page[number]",
                    "The page number must be a whole number from 1.",
                ));
            }
        };
        let count = if total {
            Some(builder.clone().count().await?)
        } else {
            None
        };
        let rows: Vec<Row> = self
            .ordered(builder, false)?
            .limit(size + u64::from(!total))
            .offset((number - 1) * size)
            .get()
            .await?;
        let mut rows: Vec<Map<String, Value>> = rows.into_iter().map(|row| row.0).collect();
        let last_page = count.map(|count| count.div_ceil(size).max(1));
        let has_more = match last_page {
            Some(last_page) => number < last_page,
            None => rows.len() as u64 > size,
        };
        rows.truncate(usize::try_from(size).unwrap_or(usize::MAX));

        let url = |number: u64| self.page_url(json!({ "size": size, "number": number }));
        let mut links = Map::new();
        links.insert("first".into(), url(1));
        links.insert(
            "prev".into(),
            if number > 1 {
                url(number - 1)
            } else {
                Value::Null
            },
        );
        links.insert(
            "next".into(),
            if has_more {
                url(number + 1)
            } else {
                Value::Null
            },
        );
        if let Some(last_page) = last_page {
            links.insert("last".into(), url(last_page));
        }
        let mut meta = Map::new();
        meta.insert("number".into(), json!(number));
        meta.insert("size".into(), json!(size));
        if let Some(count) = count {
            meta.insert("total".into(), json!(count));
        }
        Ok((rows, Value::Object(links), json!({ "page": meta })))
    }

    async fn cursor_page(
        &self,
        builder: Builder,
        page: &Map<String, Value>,
        size: u64,
    ) -> laravel::Result<(Vec<Map<String, Value>>, Value, Value)> {
        let columns: Vec<(String, bool)> = self
            .sort_columns()?
            .into_iter()
            .map(|(column, descending)| (qualified(&self.resource.table, &column), descending))
            .collect();
        let cursor = self.cursor(page)?;
        let mut builder = builder;
        if let Some((values, _, parameter)) = &cursor {
            let condition = cursor_condition(
                &columns,
                values,
                cursor.as_ref().is_some_and(|(_, next, _)| !next),
            )
            .ok_or_else(|| {
                error(
                    ApiErrorCode::InvalidPage,
                    parameter,
                    "The cursor does not match this sort. Start again from the first page.",
                )
            })?;
            builder = builder.filter(condition);
        }
        let backwards = cursor.as_ref().is_some_and(|(_, next, _)| !next);
        let rows: Vec<Row> = self
            .ordered(builder, backwards)?
            .limit(size + 1)
            .get()
            .await?;
        let mut rows: Vec<Map<String, Value>> = rows.into_iter().map(|row| row.0).collect();
        let has_more = rows.len() as u64 > size;
        rows.truncate(usize::try_from(size).unwrap_or(usize::MAX));
        if backwards {
            rows.reverse();
        }

        let encode = |row: &Map<String, Value>, next: bool| {
            let mut cursor = Map::new();
            for (column, _) in &columns {
                let name = column.rsplit('.').next().unwrap_or(column);
                cursor.insert(
                    column.clone(),
                    row.get(name).cloned().unwrap_or(Value::Null),
                );
            }
            cursor.insert("_pointsToNextItems".into(), Value::Bool(next));
            URL_SAFE_NO_PAD.encode(serde_json::to_vec(&cursor).unwrap_or_default())
        };
        let next = match (&cursor, rows.last()) {
            (None, _) if !has_more => None,
            (Some((_, true, _)), _) if !has_more => None,
            (_, Some(last)) => Some(encode(last, true)),
            (_, None) => None,
        };
        let previous = match (&cursor, rows.first()) {
            (None, _) => None,
            (Some((_, false, _)), _) if !has_more => None,
            (_, Some(first)) => Some(encode(first, false)),
            (_, None) => None,
        };

        let mut links = Map::new();
        links.insert("first".into(), self.page_url(json!({ "size": size })));
        links.insert(
            "prev".into(),
            previous.map_or(Value::Null, |cursor| {
                self.page_url(json!({ "size": size, "before": cursor }))
            }),
        );
        links.insert(
            "next".into(),
            next.map_or(Value::Null, |cursor| {
                self.page_url(json!({ "size": size, "after": cursor }))
            }),
        );
        Ok((
            rows,
            Value::Object(links),
            json!({ "page": { "size": size } }),
        ))
    }

    /// The decoded cursor: its values, whether it points to the next items, and its parameter.
    #[allow(clippy::type_complexity)]
    fn cursor(
        &self,
        page: &Map<String, Value>,
    ) -> laravel::Result<Option<(Map<String, Value>, bool, &'static str)>> {
        if page.contains_key("after") && page.contains_key("before") {
            return Err(error(
                ApiErrorCode::InvalidPage,
                "page[before]",
                "Use page[after] or page[before], not both.",
            ));
        }
        for (key, next, parameter) in [
            ("after", true, "page[after]"),
            ("before", false, "page[before]"),
        ] {
            let Some(value) = page.get(key) else { continue };
            let decoded = value.as_str().and_then(decode_cursor).ok_or_else(|| {
                error(
                    ApiErrorCode::InvalidPage,
                    parameter,
                    "The cursor is not valid. Use the links from a previous response.",
                )
            })?;
            return Ok(Some((decoded, next, parameter)));
        }
        Ok(None)
    }

    /// A link to another page: the client's own query string, with its page parameters replaced.
    fn page_url(&self, page: Value) -> Value {
        let mut parameters: Map<String, Value> = self
            .client
            .iter()
            .filter(|(key, _)| key.as_str() != "page")
            .map(|(key, value)| (key.clone(), value.clone()))
            .collect();
        parameters.insert("page".into(), page);
        // Null parameters were empty strings in the request, and links keep them empty.
        let parameters = restore_empty(parameters);
        Value::String(format!(
            "{}?{}",
            self.request.url(),
            query_string::build(&parameters)
        ))
    }

    /// The resource objects for the rows, and the `included` member when the request includes
    /// relationships.
    async fn render(
        &self,
        rows: Vec<Map<String, Value>>,
    ) -> laravel::Result<(Vec<Value>, Option<Value>)> {
        let fieldsets: HashMap<String, Vec<String>> = match self.parameters.get("fields") {
            Some(Value::Object(fieldsets)) => fieldsets
                .iter()
                .filter_map(|(kind, fields)| {
                    Some((
                        kind.clone(),
                        fields.as_str()?.split(',').map(str::to_owned).collect(),
                    ))
                })
                .collect(),
            _ => HashMap::new(),
        };
        let paths: Vec<String> = match self.parameters.get("include") {
            Some(Value::String(include)) => {
                let mut paths: Vec<String> = Vec::new();
                for path in include
                    .split(',')
                    .map(str::trim)
                    .filter(|path| !path.is_empty())
                {
                    if !paths.iter().any(|known| known == path) {
                        paths.push(path.to_owned());
                    }
                }
                paths
            }
            _ => Vec::new(),
        };

        let root = self.resource.clone();
        let data_keys: Vec<(String, String)> = rows
            .iter()
            .map(|row| (root.kind.clone(), id_of(row, &root.key)))
            .collect();
        let mut records: HashMap<(String, String), Map<String, Value>> = HashMap::new();
        for (key, row) in data_keys.iter().zip(&rows) {
            records.insert(key.clone(), row.clone());
        }
        let mut linkage: HashMap<(String, String), Map<String, Value>> = HashMap::new();
        let mut included: Vec<(String, String)> = Vec::new();

        for path in &paths {
            let mut frontier: Vec<(String, String)> = data_keys.clone();
            let mut kind = root.kind.clone();
            for segment in path.split('.') {
                let Some(resource) = self.resource(&kind).cloned() else {
                    break;
                };
                let Some(relationship) = resource.relationship(segment).cloned() else {
                    break;
                };
                let Some(related) = self.resource(&relationship.related).cloned() else {
                    break;
                };
                let mut next = Vec::new();
                match &relationship.link {
                    Link::BelongsTo { foreign_key } => {
                        let keys: Vec<String> = unique(frontier.iter().filter_map(|key| {
                            let value = records.get(key)?.get(foreign_key)?;
                            (!value.is_null()).then(|| scalar(value))
                        }));
                        let found = load(&related, &related.key, keys).await?;
                        for key in &frontier {
                            let target = records
                                .get(key)
                                .and_then(|row| row.get(foreign_key))
                                .filter(|value| !value.is_null())
                                .map(scalar);
                            let data = match target.and_then(|id| {
                                found.iter().find(|row| id_of(row, &related.key) == id)
                            }) {
                                Some(row) => {
                                    let related_key =
                                        (related.kind.clone(), id_of(row, &related.key));
                                    records
                                        .entry(related_key.clone())
                                        .or_insert_with(|| row.clone());
                                    next.push(related_key.clone());
                                    json!({ "id": related_key.1, "type": related_key.0 })
                                }
                                None => Value::Null,
                            };
                            linkage
                                .entry(key.clone())
                                .or_default()
                                .insert(segment.to_owned(), json!({ "data": data }));
                        }
                    }
                    Link::HasMany { foreign_key } => {
                        let ids: Vec<String> = unique(frontier.iter().map(|(_, id)| id.clone()));
                        let found = load(&related, foreign_key, ids).await?;
                        for key in &frontier {
                            let mut data = Vec::new();
                            for row in found.iter().filter(|row| {
                                row.get(foreign_key).map(scalar).as_deref() == Some(key.1.as_str())
                            }) {
                                let related_key = (related.kind.clone(), id_of(row, &related.key));
                                records
                                    .entry(related_key.clone())
                                    .or_insert_with(|| row.clone());
                                next.push(related_key.clone());
                                data.push(json!({ "id": related_key.1, "type": related_key.0 }));
                            }
                            linkage
                                .entry(key.clone())
                                .or_default()
                                .insert(segment.to_owned(), json!({ "data": data }));
                        }
                    }
                }
                for key in &next {
                    if !included.contains(key) && !data_keys.contains(key) {
                        included.push(key.clone());
                    }
                }
                frontier = unique(next);
                kind = related.kind.clone();
            }
        }

        let object = |key: &(String, String)| -> Option<Value> {
            let resource = self.resource(&key.0)?;
            let row = records.get(key)?;
            Some(resource.object(
                row,
                fieldsets.get(&key.0).map(Vec::as_slice),
                linkage.get(key).cloned(),
            ))
        };
        let data = data_keys.iter().filter_map(object).collect();
        let included =
            (!paths.is_empty()).then(|| Value::Array(included.iter().filter_map(object).collect()));
        Ok((data, included))
    }
}

/// Rows of `resource` whose `column` is one of `values`, by key.
async fn load(
    resource: &Resource,
    column: &str,
    values: Vec<String>,
) -> laravel::Result<Vec<Map<String, Value>>> {
    if values.is_empty() {
        return Ok(Vec::new());
    }
    let rows: Vec<Row> = db::table(resource.table.as_str())
        .filter(col(column).is_in(values))
        .order_by(col(resource.key.as_str()).asc())
        .get()
        .await?;
    Ok(rows.into_iter().map(|row| row.0).collect())
}

fn unique<T: PartialEq + Clone>(items: impl IntoIterator<Item = T>) -> Vec<T> {
    let mut unique = Vec::new();
    for item in items {
        if !unique.contains(&item) {
            unique.push(item);
        }
    }
    unique
}

fn scalar(value: &Value) -> String {
    match value {
        Value::String(text) => text.clone(),
        other => other.to_string(),
    }
}

/// The condition for rows after (or before) the cursor's values, in the sort order: for sorts
/// `a, b`, `a > x or (a = x and b > y)`, with each comparison flipped for descending columns and
/// for cursors pointing back.
fn cursor_condition(
    columns: &[(String, bool)],
    values: &Map<String, Value>,
    backwards: bool,
) -> Option<db::Condition> {
    let mut condition: Option<db::Condition> = None;
    for (column, descending) in columns.iter().rev() {
        let value = bind(values.get(column)?);
        let greater = *descending == backwards;
        let compare = if greater {
            col(column.as_str()).gt(value.clone())
        } else {
            col(column.as_str()).lt(value.clone())
        };
        condition = Some(match condition {
            None => compare,
            Some(rest) => compare | (col(column.as_str()).eq(value) & rest),
        });
    }
    condition
}

/// A cursor value as a query binding.
fn bind(value: &Value) -> db::Value<'static> {
    match value {
        Value::Number(number) => match number.as_i64() {
            Some(integer) => db::Value::BigInteger(Some(integer)),
            None => db::Value::Double(Some(number.as_f64().unwrap_or_default())),
        },
        Value::Bool(flag) => db::Value::Boolean(Some(*flag)),
        Value::String(text) => db::Value::Text(Some(text.clone().into())),
        other => db::Value::Text(Some(other.to_string().into())),
    }
}

/// A cursor from `page[after]` or `page[before]`, as Laravel encodes them: base64 JSON, with `-`
/// and `_` for `+` and `/` and no padding.
fn decode_cursor(encoded: &str) -> Option<Map<String, Value>> {
    let standard = encoded.replace('-', "+").replace('_', "/");
    let padded = format!("{standard}{}", "=".repeat((4 - standard.len() % 4) % 4));
    let bytes = STANDARD.decode(padded).ok()?;
    let Value::Object(mut map) = serde_json::from_slice::<Value>(&bytes).ok()? else {
        return None;
    };
    map.remove("_pointsToNextItems");
    Some(map)
}

/// Empty strings become null, as Laravel's ConvertEmptyStringsToNull middleware makes them.
fn nulls(map: Map<String, Value>) -> Map<String, Value> {
    map.into_iter()
        .map(|(key, value)| {
            let value = match value {
                Value::String(text) if text.is_empty() => Value::Null,
                Value::Object(map) => Value::Object(nulls(map)),
                other => other,
            };
            (key, value)
        })
        .collect()
}

fn restore_empty(map: Map<String, Value>) -> Map<String, Value> {
    map.into_iter()
        .map(|(key, value)| {
            let value = match value {
                Value::Null => Value::String(String::new()),
                Value::Object(map) => Value::Object(restore_empty(map)),
                other => other,
            };
            (key, value)
        })
        .collect()
}

/// Maps each entry of a comma-separated list, keeping empty entries for validation to reject.
fn map_list(list: &str, map: impl Fn(&str) -> String) -> String {
    list.split(',')
        .map(|entry| {
            if entry.is_empty() {
                String::new()
            } else {
                map(entry)
            }
        })
        .collect::<Vec<_>>()
        .join(",")
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn cursors_decode_as_laravel_encodes_them() {
        // From the PHP playground: GET /v1/orders?page[size]=1, newest first.
        let decoded = decode_cursor(
            "eyJvcmRlcnMuY3JlYXRlZF9hdCI6IjIwMjYtMTItMDEgMTg6NTI6MjMiLCJvcmRlcnMuaWQiOjE1LCJfcG9pbnRzVG9OZXh0SXRlbXMiOnRydWV9",
        )
        .unwrap();
        assert_eq!(
            Value::Object(decoded),
            json!({ "orders.created_at": "2026-12-01 18:52:23", "orders.id": 15 })
        );
        assert!(decode_cursor("zzz").is_none());
        assert!(decode_cursor("WzFd").is_none(), "a list is not a cursor");
    }

    #[test]
    fn empty_values_are_null_and_restored_in_links() {
        let parameters = nulls(query_string::parse("include=&fields[orders]=&sort=a"));
        assert_eq!(
            Value::Object(parameters.clone()),
            json!({ "include": null, "fields": { "orders": null }, "sort": "a" })
        );
        assert_eq!(
            query_string::build(&restore_empty(parameters)),
            "include=&fields%5Borders%5D=&sort=a"
        );
    }

    #[test]
    fn lists_map_each_entry_and_keep_empty_ones() {
        assert_eq!(map_list("a,,-b", |entry| entry.to_uppercase()), "A,,-B");
    }
}
