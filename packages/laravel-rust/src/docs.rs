//! The API reference and changelog pages, as the PHP package's `DocsController` serves them at
//! `api.docs.path`: Scalar (or Redoc) over the OpenAPI document of each offered version, and
//! the changelog rendered from each version's changes.

use laravel::http::{Request, Response};
use serde_json::{Map, Value, json};

use crate::errors::{ApiError, ApiErrorCode};
use crate::versioning::{ApiVersion, HEADER, VersionChange};
use crate::{State, time};

const SCALAR_CSS: &str = include_str!("../resources/docs/scalar.css");

// Each renderer's script at a fixed version, with the hash of that file, as the PHP package's
// `api.docs` has them. The page runs whatever these URLs serve, so the browser checks the hash.
const SCALAR_URL: &str =
    "https://cdn.jsdelivr.net/npm/@scalar/api-reference@1.86.1/dist/browser/standalone.js";
const SCALAR_INTEGRITY: &str =
    "sha384-v1p/+OBXCeOjkLrNN8uhg7ZOlv9i0cnHZzvLyo2n6tk/P+xsqdL3Lqj89PT3V1Ly";
const REDOC_URL: &str = "https://cdn.redoc.ly/redoc/v2.5.4/bundles/redoc.standalone.js";
const REDOC_INTEGRITY: &str =
    "sha384-w447zOpYfw/1Tv/5AK9NfHTlQIqE3RVR6KY62jCyy9zNDgO64cMwGGP1Fj0zJVf5";

/// Which page renders the reference.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Renderer {
    /// Scalar, which switches between versions itself.
    Scalar,
    /// Redoc, which shows one version, with a select to reload the page with another.
    Redoc,
}

/// `api.docs` in the PHP package. Mount the pages with [`routes`].
#[derive(Clone)]
pub struct Docs {
    pub(crate) path: String,
    renderer: Renderer,
    scalar_url: String,
    scalar_integrity: Option<String>,
    scalar_config: Map<String, Value>,
    redoc_url: String,
    redoc_integrity: Option<String>,
    pub(crate) lint_fails: bool,
}

impl Default for Docs {
    fn default() -> Self {
        Self {
            path: "docs".to_owned(),
            renderer: Renderer::Scalar,
            scalar_url: SCALAR_URL.to_owned(),
            scalar_integrity: Some(SCALAR_INTEGRITY.to_owned()),
            scalar_config: Map::new(),
            redoc_url: REDOC_URL.to_owned(),
            redoc_integrity: Some(REDOC_INTEGRITY.to_owned()),
            lint_fails: false,
        }
    }
}

impl Docs {
    /// The defaults: Scalar at `/docs`.
    #[must_use]
    pub fn new() -> Self {
        Self::default()
    }

    /// Where [`routes`] mounts the pages (`api.docs.path`, `docs`).
    #[must_use]
    pub fn path(mut self, path: &str) -> Self {
        path.trim_matches('/').clone_into(&mut self.path);
        self
    }

    /// Which page renders the reference (`api.docs.renderer`).
    #[must_use]
    pub const fn renderer(mut self, renderer: Renderer) -> Self {
        self.renderer = renderer;
        self
    }

    /// Where Scalar is loaded from (`api.docs.scalar.url`): a fixed version on jsDelivr unless
    /// set. The default's hash does not fit another file, so this loads `url` unchecked until
    /// [`scalar_integrity`](Self::scalar_integrity) gives its hash.
    #[must_use]
    pub fn scalar_url(mut self, url: &str) -> Self {
        url.clone_into(&mut self.scalar_url);
        self.scalar_integrity = None;
        self
    }

    /// The hash of the file at [`scalar_url`](Self::scalar_url), such as `sha384-…`
    /// (`api.docs.scalar.integrity`). The browser only runs the script when it matches, so a
    /// file that changed on the CDN never runs on the reference. Call it after `scalar_url`.
    #[must_use]
    pub fn scalar_integrity(mut self, integrity: &str) -> Self {
        self.scalar_integrity = Some(integrity.to_owned());
        self
    }

    /// Options for `Scalar.createApiReference` (`api.docs.scalar.config`), such as `theme`.
    /// Without a `theme` or `customCss`, the reference uses Fusion Stack's colours. Scalar's
    /// developer toolbar and AI assistant are off unless set here.
    #[must_use]
    pub fn scalar_config(mut self, config: Map<String, Value>) -> Self {
        self.scalar_config = config;
        self
    }

    /// Whether `api:docs:lint` exits with an error when anything has no description, for CI
    /// (`api.docs.lint` set to `fail`). It only warns by default.
    #[must_use]
    pub const fn lint_fails(mut self, fails: bool) -> Self {
        self.lint_fails = fails;
        self
    }

    /// Where Redoc is loaded from (`api.docs.redoc.url`): a fixed version on Redoc's CDN unless
    /// set. The default's hash does not fit another file, so this loads `url` unchecked until
    /// [`redoc_integrity`](Self::redoc_integrity) gives its hash.
    #[must_use]
    pub fn redoc_url(mut self, url: &str) -> Self {
        url.clone_into(&mut self.redoc_url);
        self.redoc_integrity = None;
        self
    }

    /// The hash of the file at [`redoc_url`](Self::redoc_url), such as `sha384-…`
    /// (`api.docs.redoc.integrity`). Call it after `redoc_url`.
    #[must_use]
    pub fn redoc_integrity(mut self, integrity: &str) -> Self {
        self.redoc_integrity = Some(integrity.to_owned());
        self
    }
}

/// Registers the reference at `/{path}`, each version's document at `/{path}/openapi.json`, and
/// the changelog at `/{path}/changelog`. Wrap the call in a group to add middleware, such as
/// authentication.
pub fn routes(route: &mut laravel::routing::Router) {
    let path = crate::STATE.get().map_or_else(
        || Docs::default().path,
        |state| state.config.docs.path.clone(),
    );
    route.prefix(&format!("/{path}")).group(|route| {
        route.get("/", reference);
        route.get("/openapi.json", openapi);
        route.get("/changelog", changelog);
    });
}

/// A version the docs offer.
struct Offered {
    version: ApiVersion,
    label: String,
    latest: bool,
}

/// A document the reference lists.
struct Document {
    title: String,
    slug: String,
    url: String,
    default: bool,
}

fn state() -> laravel::Result<&'static State> {
    crate::STATE.get().map(AsRef::as_ref).ok_or_else(|| {
        ApiError::new(
            ApiErrorCode::ServerError,
            "Fusion Stack is not registered as a service provider.",
        )
        .into_error()
    })
}

/// The released versions that are not retired, newest first, or `None` while versioning is off.
fn offered(state: &State) -> Option<Vec<Offered>> {
    let registry = state.registry.as_ref()?;
    let now = time::now();
    Some(
        registry
            .history()
            .into_iter()
            .filter(|(version, _)| {
                !registry.is_unreleased(version) && !registry.is_retired(version, now)
            })
            .map(|(version, _)| {
                let latest = *version == registry.latest;
                // Short enough for Scalar's switcher, which truncates longer labels.
                let note = if latest {
                    Some("latest".to_owned())
                } else {
                    registry.deprecation(version).map(|deprecation| {
                        deprecation.sunset.map_or_else(
                            || "deprecated".to_owned(),
                            |sunset| format!("sunset {}", time::date(sunset)),
                        )
                    })
                };
                Offered {
                    version: version.clone(),
                    label: note
                        .map_or_else(|| version.to_string(), |note| format!("{version} ({note})")),
                    latest,
                }
            })
            .collect(),
    )
}

fn url(request: &Request, state: &State, page: &str) -> String {
    let base = format!("{}/{}", request.origin(), state.config.docs.path);
    if page.is_empty() {
        base
    } else {
        format!("{base}/{page}")
    }
}

fn title(state: &State) -> String {
    state
        .config
        .openapi
        .title
        .clone()
        .or_else(|| std::env::var("APP_NAME").ok())
        .filter(|title| !title.is_empty())
        .unwrap_or_else(|| "API reference".to_owned())
}

/// `2026-11-30.atlas` as `2026-11-30-atlas`, for Scalar's URLs and the Redoc select.
fn slug(version: &str) -> String {
    let mut slug = String::new();
    for character in version.to_lowercase().chars() {
        if character.is_alphanumeric() {
            slug.push(character);
        } else if !slug.is_empty() && !slug.ends_with('-') {
            slug.push('-');
        }
    }
    slug.trim_end_matches('-').to_owned()
}

/// The reference page.
///
/// # Errors
///
/// When Fusion Stack is not registered.
pub async fn reference(request: Request) -> laravel::Result<Response> {
    let state = state()?;
    let openapi = url(&request, state, "openapi.json");
    let documents: Vec<Document> = match offered(state) {
        None => vec![Document {
            title: title(state),
            slug: "api".to_owned(),
            url: openapi,
            default: true,
        }],
        Some(versions) => versions
            .into_iter()
            .map(|entry| Document {
                slug: slug(&entry.version.to_string()),
                url: format!(
                    "{openapi}?version={}",
                    query_value(&entry.version.to_string())
                ),
                title: entry.label,
                default: entry.latest,
            })
            .collect(),
    };
    Ok(match state.config.docs.renderer {
        Renderer::Scalar => scalar(state, &documents),
        Renderer::Redoc => redoc(&request, state, &documents),
    })
}

/// The OpenAPI document for `?version=`, or the latest, with a link to the changelog.
///
/// # Errors
///
/// A 404 for a version the docs do not offer.
pub async fn openapi(request: Request) -> laravel::Result<Response> {
    let state = state()?;
    let version = match offered(state) {
        None => None,
        Some(versions) => {
            let query = crate::query_string::parse(request.uri().query().unwrap_or_default());
            match query.get("version").and_then(Value::as_str) {
                None => None,
                Some(requested) => {
                    let named = state.registry.as_ref().and_then(|r| r.named(requested));
                    if !versions
                        .iter()
                        .any(|entry| Some(&entry.version) == named.as_ref())
                    {
                        return Err(ApiError::new(
                            ApiErrorCode::NotFound,
                            format!("The docs do not offer API version [{requested}]."),
                        )
                        .into_error());
                    }
                    Some(requested.to_owned())
                }
            }
        }
    };
    let mut document = crate::openapi::generate(version.as_deref())
        .map_err(|message| ApiError::new(ApiErrorCode::NotFound, message).into_error())?;
    if state.registry.is_some()
        && let Some(info) = document.get_mut("info").and_then(Value::as_object_mut)
    {
        let link = format!(
            "[Changelog]({}): what changed in each version.",
            url(&request, state, "changelog")
        );
        let description = info
            .get("description")
            .and_then(Value::as_str)
            .unwrap_or_default();
        info.insert(
            "description".into(),
            json!(format!("{description}\n\n{link}").trim()),
        );
    }
    let mut http = laravel::axum::http::Response::new(laravel::axum::body::Body::from(
        serde_json::to_vec(&document).unwrap_or_default(),
    ));
    http.headers_mut().insert(
        laravel::http::header::CONTENT_TYPE,
        laravel::http::HeaderValue::from_static("application/json"),
    );
    Ok(Response::from_http(http))
}

/// The changelog page.
///
/// # Errors
///
/// A 404 while versioning is off.
pub async fn changelog(request: Request) -> laravel::Result<Response> {
    let state = state()?;
    if state.registry.is_none() {
        return Err(ApiError::new(
            ApiErrorCode::NotFound,
            "The API has no versions, so it has no changelog.",
        )
        .into_error());
    }
    let html = markdown_to_html(&markdown(false));
    let back = escape(&url(&request, state, ""));
    Ok(page(
        &format!("Changelog · {}", title(state)),
        &format!(
            r#"<style>
  :root {{ color-scheme: light dark; --fg: #1c1326; --muted: #5f5468; --line: #efe4db; --code: #fbf6f2; --link: #c2410c; --bg: #ffffff; }}
  @media (prefers-color-scheme: dark) {{ :root {{ --fg: #f6eefb; --muted: #b3a6c0; --line: #2a2035; --code: #1d1528; --link: #ff8a5c; --bg: #140e1c; }} }}
  html {{ background: var(--bg); }}
  body {{ font: 16px/1.65 system-ui, sans-serif; color: var(--fg); max-width: 46rem; margin: 2.5rem auto; padding: 0 1.25rem; }}
  h1 {{ letter-spacing: -0.02em; }}
  h2 {{ margin-top: 2rem; padding-top: 1rem; border-top: 1px solid var(--line); letter-spacing: -0.01em; }}
  li {{ color: var(--muted); }}
  code {{ font: 0.875em ui-monospace, monospace; color: var(--fg); background: var(--code); padding: 0.1em 0.35em; border-radius: 4px; }}
  a {{ color: var(--link); text-underline-offset: 3px; }}
</style>
<nav><a href="{back}">← API reference</a></nav>
{html}"#
        ),
    ))
}

/// The changelog as Markdown: each released version's breaking changes, newest first, as the
/// PHP package's `api:changelog` writes it. `unreleased` also lists versions newer than the
/// latest. Empty while versioning is off or Fusion Stack is not registered.
#[must_use]
pub fn markdown(unreleased: bool) -> String {
    let Some(registry) = crate::STATE.get().and_then(|state| state.registry.as_ref()) else {
        return String::new();
    };
    let now = time::now();
    let history: Vec<_> = registry
        .history()
        .into_iter()
        .filter(|(version, _)| unreleased || !registry.is_unreleased(version))
        .collect();
    let guide = registry
        .upgrade_guide_url
        .as_ref()
        .map(|url| format!(" See the [upgrade guide]({url})."))
        .unwrap_or_default();
    let mut lines = vec![
        "# Changelog".to_owned(),
        String::new(),
        format!(
            "Breaking changes in each API version, newest first. Requests choose a version with the `{}` header.{guide}",
            header_name()
        ),
    ];
    let oldest = history.len().saturating_sub(1);
    for (index, (version, changes)) in history.iter().enumerate() {
        lines.extend([String::new(), format!("## {version}"), String::new()]);
        let status = registry.status(version, now);
        if !status.is_empty() {
            let mut characters = status.chars();
            let first = characters
                .next()
                .map(|c| c.to_uppercase().collect::<String>());
            lines.extend([
                format!("_{}{}._", first.unwrap_or_default(), characters.as_str()),
                String::new(),
            ]);
        }
        if changes.is_empty() {
            lines.push(
                if index == oldest {
                    "The first version."
                } else {
                    "No breaking changes."
                }
                .to_owned(),
            );
            continue;
        }
        for change in *changes {
            lines.push(format!("- {}", describe(change.as_ref(), version)));
        }
    }
    lines.join("\n") + "\n"
}

/// `Api-Version`, as the header is written.
fn header_name() -> String {
    HEADER
        .split('-')
        .map(|part| {
            let mut characters = part.chars();
            characters
                .next()
                .map(|first| first.to_uppercase().chain(characters).collect::<String>())
                .unwrap_or_default()
        })
        .collect::<Vec<_>>()
        .join("-")
}

/// The change's description, or what it does to routes when it has none.
fn describe(change: &dyn VersionChange, version: &ApiVersion) -> String {
    if !change.description().is_empty() {
        return change.description().to_owned();
    }
    let route = |pattern: &&str| {
        if pattern.contains('*') {
            format!("`{pattern}`")
        } else {
            (*pattern).to_owned()
        }
    };
    let legacy: Vec<&str> = change
        .legacy_handlers()
        .into_iter()
        .map(|(pattern, _)| pattern)
        .collect();
    let parts: Vec<String> = change
        .added_routes()
        .iter()
        .map(|r| format!("Added {}", route(r)))
        .chain(
            change
                .removed_routes()
                .iter()
                .map(|r| format!("Removed {}", route(r))),
        )
        .chain(
            change
                .unavailable_to_older_versions()
                .iter()
                .map(|r| format!("{} is unavailable to versions before {version}", route(r))),
        )
        .chain(legacy.iter().map(|r| {
            format!(
                "{} changed; versions before {version} keep the previous behaviour",
                route(r)
            )
        }))
        .collect();
    if parts.is_empty() {
        "A breaking change.".to_owned()
    } else {
        parts.join("; ")
    }
}

/// Markdown as HTML, dropping raw HTML and links to anything but web and mail addresses, as
/// the PHP package renders it with `html_input: strip` and `allow_unsafe_links: false`.
fn markdown_to_html(markdown: &str) -> String {
    use pulldown_cmark::{Event, Parser, Tag};

    let events = Parser::new(markdown).filter_map(|event| match event {
        Event::Html(_) | Event::InlineHtml(_) => None,
        Event::Start(Tag::Link {
            link_type,
            dest_url,
            title,
            id,
        }) => {
            let lower = dest_url.to_lowercase();
            let unsafe_link = ["javascript:", "vbscript:", "file:", "data:"]
                .iter()
                .any(|scheme| lower.starts_with(scheme));
            Some(Event::Start(Tag::Link {
                link_type,
                dest_url: if unsafe_link { "".into() } else { dest_url },
                title,
                id,
            }))
        }
        event => Some(event),
    });
    let mut html = String::new();
    pulldown_cmark::html::push_html(&mut html, events);
    html
}

fn scalar(state: &State, documents: &[Document]) -> Response {
    let options = &state.config.docs.scalar_config;
    // The page is the application's own, so Scalar's toolbar and AI assistant, which promote
    // Scalar's services, are off unless the application turns them on.
    let mut configuration = Map::new();
    configuration.insert("showDeveloperTools".into(), json!("never"));
    configuration.insert("agent".into(), json!({ "disabled": true }));
    if !options.contains_key("theme") && !options.contains_key("customCss") {
        configuration.insert("theme".into(), json!("none"));
        configuration.insert("customCss".into(), json!(SCALAR_CSS));
    }
    for (key, value) in options {
        configuration.insert(key.clone(), value.clone());
    }
    configuration.insert(
        "sources".into(),
        Value::Array(
            documents
                .iter()
                .map(|document| {
                    json!({ "title": document.title, "slug": document.slug, "url": document.url, "default": document.default })
                })
                .collect(),
        ),
    );
    configuration.insert("metaData".into(), json!({ "title": title(state) }));
    let docs = &state.config.docs;
    let script = script(&docs.scalar_url, docs.scalar_integrity.as_deref());
    let configuration = json_in_html(&Value::Object(configuration));
    page(
        &title(state),
        &format!(
            "<div id=\"app\"></div>\n{script}\n<script>Scalar.createApiReference('#app', {configuration})</script>"
        ),
    )
}

/// Redoc shows one document, so a select reloads the page with another version.
fn redoc(request: &Request, state: &State, documents: &[Document]) -> Response {
    let query = crate::query_string::parse(request.uri().query().unwrap_or_default());
    let requested = query.get("version").and_then(Value::as_str).map(slug);
    let selected = documents
        .iter()
        .position(|document| Some(&document.slug) == requested.as_ref())
        .or_else(|| documents.iter().position(|document| document.default))
        .unwrap_or(0);
    let options: String = documents
        .iter()
        .enumerate()
        .map(|(index, document)| {
            format!(
                "<option value=\"{}\"{}>{}</option>",
                escape(&document.slug),
                if index == selected { " selected" } else { "" },
                escape(&document.title)
            )
        })
        .collect();
    let switcher = if state.registry.is_none() {
        String::new()
    } else {
        format!(
            "<label>Version <select onchange=\"location.search = '?version=' + encodeURIComponent(this.value)\">{options}</select></label>\n<a href=\"{}\">Changelog</a>",
            escape(&url(request, state, "changelog"))
        )
    };
    let url = json_in_html(&json!(documents.get(selected).map(|d| d.url.as_str())));
    let docs = &state.config.docs;
    let script = script(&docs.redoc_url, docs.redoc_integrity.as_deref());
    page(
        &title(state),
        &format!(
            r#"<style>
  body {{ margin: 0; }}
  header {{ display: flex; gap: 1.25rem; align-items: center; padding: 0.6rem 1.25rem; border-bottom: 1px solid #efe4db; font: 14px system-ui, sans-serif; color: #1c1326; }}
  header a {{ color: #c2410c; }}
  header strong {{ margin-right: auto; }}
</style>
<header><strong>{}</strong>{switcher}</header>
<div id="redoc"></div>
{script}
<script>Redoc.init({url}, {{}}, document.getElementById('redoc'))</script>"#,
            escape(&title(state))
        ),
    )
}

/// The element that loads a renderer's script. With an `integrity` hash the browser refuses a
/// file that is not the one the hash was made from.
fn script(url: &str, integrity: Option<&str>) -> String {
    match integrity.filter(|integrity| !integrity.is_empty()) {
        Some(integrity) => format!(
            "<script src=\"{}\" integrity=\"{}\" crossorigin=\"anonymous\"></script>",
            escape(url),
            escape(integrity)
        ),
        None => format!("<script src=\"{}\"></script>", escape(url)),
    }
}

fn page(title: &str, body: &str) -> Response {
    let mut http = laravel::axum::http::Response::new(laravel::axum::body::Body::from(format!(
        "<!doctype html>\n<html lang=\"en\">\n<head>\n  <meta charset=\"utf-8\">\n  <meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n  <title>{}</title>\n</head>\n<body>\n{body}\n</body>\n</html>",
        escape(title)
    )));
    http.headers_mut().insert(
        laravel::http::header::CONTENT_TYPE,
        laravel::http::HeaderValue::from_static("text/html; charset=utf-8"),
    );
    Response::from_http(http)
}

/// JSON safe inside a `<script>` element, as PHP's `JSON_HEX_TAG | JSON_HEX_AMP | JSON_HEX_APOS`.
/// These characters appear only inside JSON strings, so escaping them everywhere is safe.
fn json_in_html(value: &Value) -> String {
    serde_json::to_string(value)
        .unwrap_or_default()
        .replace('<', "\\u003C")
        .replace('>', "\\u003E")
        .replace('&', "\\u0026")
        .replace('\'', "\\u0027")
}

/// HTML-escapes text, as Laravel's `e()`.
fn escape(text: &str) -> String {
    text.replace('&', "&amp;")
        .replace('<', "&lt;")
        .replace('>', "&gt;")
        .replace('"', "&quot;")
        .replace('\'', "&#039;")
}

/// A query string value, with the characters that would end it encoded.
fn query_value(value: &str) -> String {
    value
        .replace('%', "%25")
        .replace('&', "%26")
        .replace('#', "%23")
        .replace('+', "%2B")
        .replace(' ', "%20")
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn slugs_versions_for_scalar() {
        assert_eq!(slug("2026-11-30.atlas"), "2026-11-30-atlas");
        assert_eq!(slug("2026-06-01"), "2026-06-01");
    }

    #[test]
    fn strips_raw_html_and_unsafe_links() {
        let html = markdown_to_html(
            "<script>alert(1)</script>\n\n- a <img src=x onerror=alert(1)> [x](javascript:alert(1)) [y](https://e.org)",
        );
        assert!(!html.contains("<script>"), "{html}");
        assert!(!html.contains("<img"), "{html}");
        assert!(!html.contains("javascript:"), "{html}");
        assert!(html.contains(r#"<a href="https://e.org">y</a>"#), "{html}");
    }

    #[test]
    fn loads_scripts_at_a_fixed_version_with_their_hash() {
        let docs = Docs::new();
        assert_eq!(
            script(&docs.scalar_url, docs.scalar_integrity.as_deref()),
            format!(
                r#"<script src="{SCALAR_URL}" integrity="{SCALAR_INTEGRITY}" crossorigin="anonymous"></script>"#
            )
        );
        assert_eq!(
            script(&docs.redoc_url, docs.redoc_integrity.as_deref()),
            format!(
                r#"<script src="{REDOC_URL}" integrity="{REDOC_INTEGRITY}" crossorigin="anonymous"></script>"#
            )
        );
        // A version in the URL, so the CDN cannot serve a newer file at it.
        assert!(SCALAR_URL.contains("@1.86.1/") && REDOC_URL.contains("/v2.5.4/"));
    }

    #[test]
    fn another_url_is_not_checked_against_the_default_hash() {
        // The default hash would make the browser refuse any other file.
        let docs = Docs::new()
            .scalar_url("/vendor/scalar.js?a=1&b=2")
            .redoc_url("/vendor/redoc.js");
        assert_eq!(
            script(&docs.scalar_url, docs.scalar_integrity.as_deref()),
            r#"<script src="/vendor/scalar.js?a=1&amp;b=2"></script>"#
        );
        assert_eq!(
            script(&docs.redoc_url, docs.redoc_integrity.as_deref()),
            r#"<script src="/vendor/redoc.js"></script>"#
        );

        let docs = docs
            .scalar_integrity("sha384-own")
            .redoc_integrity("sha384-\"own");
        assert_eq!(
            script(&docs.scalar_url, docs.scalar_integrity.as_deref()),
            r#"<script src="/vendor/scalar.js?a=1&amp;b=2" integrity="sha384-own" crossorigin="anonymous"></script>"#
        );
        assert_eq!(
            script(&docs.redoc_url, docs.redoc_integrity.as_deref()),
            r#"<script src="/vendor/redoc.js" integrity="sha384-&quot;own" crossorigin="anonymous"></script>"#
        );
    }

    #[test]
    fn keeps_json_inside_script_elements() {
        assert_eq!(
            json_in_html(&json!({ "css": "</style><b>'&'" })),
            r#"{"css":"\u003C/style\u003E\u003Cb\u003E\u0027\u0026\u0027"}"#
        );
    }
}
