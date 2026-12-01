<script setup lang="ts">
import { computed, ref } from 'vue';
import { withBase } from 'vitepress';

// The hero's example: the playground's real rename of customers.name to full_name.
const versions = [
  { id: '2026-11-30.atlas', label: 'Latest', field: 'full_name' },
  { id: '2026-06-01', label: 'Pinned client', field: 'name' },
] as const;
const selected = ref<(typeof versions)[number]['id']>('2026-06-01');
const current = computed(() => versions.find((v) => v.id === selected.value)!);

// One switch picks the stack for the install command and the code samples.
const stacks = [
  { id: 'php', label: 'Laravel (PHP)', install: 'composer require fusion-stack/laravel' },
  { id: 'rust', label: 'Laravel for Rust', install: 'cargo add fusion-stack-laravel-rust' },
] as const;
const stack = ref<(typeof stacks)[number]['id']>('php');
const install = computed(() => stacks.find((s) => s.id === stack.value)!.install);

const copied = ref(false);
async function copy() {
  await navigator.clipboard.writeText(install.value);
  copied.value = true;
  setTimeout(() => (copied.value = false), 1500);
}

const features = [
  { title: 'Date-based versioning', link: '/concepts/versioning', text: 'Change the API whenever you need to. Each client stays on the version it was built against, translated by small version change classes.' },
  { title: 'JSON:API queries', link: '/reference/queries', text: 'Includes, sparse fieldsets, filters, sorts and cursor pagination, allowed per endpoint. Anything else is a clear 400, never a silent fallback.' },
  { title: 'API keys and scopes', link: '/concepts/authentication', text: 'Hashed API keys pinned to a version, your own guards, and per-endpoint scopes with #\u2060[RequiresScope] or the RequiresScope middleware.' },
  { title: 'Idempotency', link: '/concepts/idempotency', text: 'Retries with an Idempotency-Key replay the first response, so a flaky network never places an order twice.' },
  { title: 'HTTP caching', link: '/concepts/caching', text: 'ETags per version, 304 Not Modified, Cache-Control and Vary out of the box, and an opt-in response cache.' },
  { title: 'Errors you can branch on', link: '/reference/errors', text: 'Every failure in one format, with a stable code, the field at fault and a request ID to find it in the logs.' },
  { title: 'A typed TypeScript client', link: '/guide/client-setup', text: 'Generated from your API. It knows every include, filter and sort, and has a Nuxt module ready to use.' },
  { title: 'An API reference that writes itself', link: '/concepts/api-reference', text: 'OpenAPI 3.1 and a reference at /docs with a version switcher and changelog, linted in CI.' },
  { title: 'Tools for AI agents', link: '/guide/mcp', text: 'Expose endpoints over MCP with #\u2060[McpTool], through the same keys, scopes and rate limits. Laravel (PHP) only for now.' },
];

const paths = [
  { title: 'Build your first API', link: '/tutorial/', text: 'A step-by-step tutorial, from an empty machine to a deployed API with a Nuxt frontend.' },
  { title: 'Add it to your Laravel app', link: '/getting-started/existing-app', text: 'Install the package in the Laravel (PHP) app you already have, and move endpoints over one at a time.' },
  { title: 'Add it to your Rust app', link: '/getting-started/laravel-rust', text: 'Add the crate to a Laravel for Rust app: the same API format, checked against the same conformance cases.' },
];
</script>

<template>
  <div class="fs-home">
    <section class="hero container">
      <div class="hero-copy">
        <p class="pill">For Laravel (PHP 8.4+) and Laravel for Rust</p>
        <h1>Ship APIs you <em>never</em> have to break.</h1>
        <p class="lead">
          Date-based versioning, JSON:API, idempotency and HTTP caching for Laravel and Laravel for Rust, with one API
          format, a typed TypeScript client and an API reference generated from your code.
        </p>
        <div class="actions">
          <a class="btn primary" :href="withBase('/tutorial/')">Build your first API</a>
          <a class="btn" :href="withBase(stack === 'php' ? '/getting-started/quickstart' : '/getting-started/laravel-rust')">Quickstart</a>
        </div>
        <div class="stack-switch" role="tablist" aria-label="Stack">
          <button
            v-for="s in stacks"
            :key="s.id"
            role="tab"
            :aria-selected="stack === s.id"
            :class="{ active: stack === s.id }"
            @click="stack = s.id"
          >
            {{ s.label }}
          </button>
        </div>
        <button class="install" type="button" @click="copy" :aria-label="`Copy ${install}`">
          <span class="prompt">$</span> {{ install }}
          <span class="copy">{{ copied ? 'Copied' : 'Copy' }}</span>
        </button>
      </div>

      <div class="window" aria-label="One API, two versions">
        <div class="window-bar">
          <span class="dots"><i /><i /><i /></span>
          <div class="tabs" role="tablist">
            <button
              v-for="v in versions"
              :key="v.id"
              role="tab"
              :aria-selected="selected === v.id"
              :class="{ active: selected === v.id }"
              @click="selected = v.id"
            >
              {{ v.label }}
            </button>
          </div>
        </div>
<pre class="code"><span class="c"># GET a customer as this client</span>
curl api.example.com/v1/customers/1 \
  -H <span class="s">"Api-Version: {{ current.id }}"</span>

{
  <span class="k">"data"</span>: {
    <span class="k">"id"</span>: <span class="s">"1"</span>,
    <span class="k">"type"</span>: <span class="s">"customers"</span>,
    <span class="k">"attributes"</span>: {
      <span class="k hl">"{{ current.field }}"</span>: <span class="s">"Ada Lovelace"</span>,
      <span class="k">"email"</span>: <span class="s">"ada@example.com"</span>
    }
  }
}</pre>
        <p class="window-note">
          <template v-if="current.field === 'name'">
            Built before the rename, this client still gets <code>name</code>. Nothing on its side changed.
          </template>
          <template v-else>Today's API calls the field <code>full_name</code>. One version change class bridges the two.</template>
        </p>
      </div>
    </section>

    <section class="container">
      <h2 class="section-title">Everything a public API needs, already built</h2>
      <p class="section-lead">The parts every serious API ends up writing, done once and tested, in a package you update with Composer or Cargo.</p>
      <div class="grid">
        <a v-for="f in features" :key="f.title" class="card" :href="withBase(f.link)">
          <span class="card-title">{{ f.title }}</span>
          <span class="card-text">{{ f.text }}</span>
        </a>
      </div>
    </section>

    <section class="container showcase">
      <div>
        <h2 class="section-title">Breaking changes, without breaking clients</h2>
        <p class="section-lead">
          Your controllers only ever see the latest shape. Describe each breaking change once, under the date it ships,
          and older clients' requests and responses are translated on the way in and out.
        </p>
        <ul class="ticks">
          <li><code>api:version:list</code> shows every version and what changed.</li>
          <li>Deprecated versions send <code>Deprecation</code> and <code>Sunset</code> headers.</li>
          <li><code>api:version:usage</code> tells you who still uses an old version before you retire it.</li>
        </ul>
        <a class="more" :href="withBase('/concepts/versioning')">How versioning works</a>
      </div>
<pre v-if="stack === 'php'" class="code panel"><span class="kw">final class</span> <span class="t">RenameCustomerNameToFullName</span> <span class="kw">extends</span> <span class="t">VersionChange</span>
{
    <span class="kw">public</span> string <span class="v">$description</span> = <span class="s">'customer.name renamed to customer.full_name'</span>;

    <span class="kw">public</span> array <span class="v">$resources</span> = [<span class="s">'customers'</span>];

    <span class="kw">public function</span> <span class="f">transformRequest</span>(array <span class="v">$payload</span>, RequestContext <span class="v">$context</span>): array
    {
        <span class="kw">return</span> <span class="v">$this</span>-&gt;<span class="f">renameAttribute</span>(<span class="v">$payload</span>, <span class="s">'name'</span>, <span class="s">'full_name'</span>);
    }

    <span class="kw">public function</span> <span class="f">transformResponse</span>(array <span class="v">$document</span>, ResponseContext <span class="v">$context</span>): array
    {
        <span class="kw">return</span> <span class="v">$this</span>-&gt;<span class="f">renameAttribute</span>(<span class="v">$document</span>, <span class="s">'full_name'</span>, <span class="s">'name'</span>);
    }
}</pre>
<pre v-else class="code panel"><span class="kw">impl</span> <span class="t">VersionChange</span> <span class="kw">for</span> <span class="t">RenameCustomerNameToFullName</span> {
    <span class="kw">fn</span> <span class="f">description</span>(&amp;<span class="v">self</span>) -&gt; &amp;str {
        <span class="s">"customer.name renamed to customer.full_name"</span>
    }

    <span class="kw">fn</span> <span class="f">resources</span>(&amp;<span class="v">self</span>) -&gt; &amp;[&amp;<span class="kw">'static</span> str] {
        &amp;[<span class="s">"customers"</span>]
    }

    <span class="kw">fn</span> <span class="f">transform_response</span>(&amp;<span class="v">self</span>, <span class="v">document</span>: &amp;<span class="kw">mut</span> Value) {
        document::<span class="f">rename_attribute</span>(<span class="v">document</span>, <span class="v">self</span>.<span class="f">resources</span>(), <span class="s">"full_name"</span>, <span class="s">"name"</span>);
    }
}</pre>
    </section>

    <section class="container showcase reverse">
      <div>
        <h2 class="section-title">Clients ask for exactly what they need</h2>
        <p class="section-lead">
          An <code>ApiQuery</code> lists the includes, fields, filters and sorts an endpoint allows. Clients get precise
          errors for everything else, so a typo never returns the wrong data.
        </p>
        <a class="more" :href="withBase('/reference/queries')">The queries reference</a>
      </div>
<pre class="code panel"><template v-if="stack === 'php'"><span class="kw">final class</span> <span class="t">OrderQuery</span> <span class="kw">extends</span> <span class="t">ApiQuery</span>
{
    <span class="kw">protected</span> array <span class="v">$includes</span> = [<span class="s">'customer'</span>];

    <span class="kw">protected</span> array <span class="v">$filters</span> = [
        <span class="s">'status'</span> =&gt; [<span class="s">'eq'</span>, <span class="s">'in'</span>],
        <span class="s">'total_cents'</span> =&gt; [<span class="s">'gte'</span>, <span class="s">'lte'</span>, <span class="s">'gt'</span>, <span class="s">'lt'</span>],
    ];

    <span class="kw">protected</span> array <span class="v">$sorts</span> = [<span class="s">'created_at'</span>, <span class="s">'total_cents'</span>];
}

</template><template v-else><span class="kw">fn</span> <span class="f">orders</span>() -&gt; <span class="t">ApiQuery</span> {
    <span class="t">ApiQuery</span>::<span class="f">new</span>(<span class="s">"orders"</span>)
        .<span class="f">includes</span>([<span class="s">"customer"</span>])
        .<span class="f">filter</span>(<span class="s">"status"</span>, [<span class="s">"eq"</span>, <span class="s">"in"</span>])
        .<span class="f">filter</span>(<span class="s">"total_cents"</span>, [<span class="s">"gte"</span>, <span class="s">"lte"</span>, <span class="s">"gt"</span>, <span class="s">"lt"</span>])
        .<span class="f">sorts</span>([<span class="s">"created_at"</span>, <span class="s">"total_cents"</span>])
}
</template><span class="c"># GET /v1/orders?filter[total_cents]=5</span>
{ <span class="k">"errors"</span>: [{
    <span class="k">"status"</span>: <span class="s">"400"</span>,
    <span class="k">"code"</span>: <span class="s">"invalid_filter"</span>,
    <span class="k">"detail"</span>: <span class="s">"[total_cents] does not support [eq]. Available: gte, lte, gt, lt."</span>,
    <span class="k">"source"</span>: { <span class="k">"parameter"</span>: <span class="s">"filter[total_cents]"</span> }
}] }</pre>
    </section>

    <section class="container showcase">
      <div>
        <h2 class="section-title">A typed client, generated from your code</h2>
        <p class="section-lead">
          <code>@fusion-stack/client</code> generates TypeScript from your OpenAPI document. Include, filter and sort names
          are checked at compile time, resources come back flattened, and the client pins the version it was generated
          from. Any other language can call the same plain HTTP.
        </p>
        <a class="more" :href="withBase('/guide/client-setup')">Set up a client</a>
      </div>
<pre class="code panel"><span class="kw">import</span> { Client } <span class="kw">from</span> <span class="s">'@fusion-stack/client'</span>;
<span class="kw">import</span> { getV1Orders, version } <span class="kw">from</span> <span class="s">'./api'</span>;

<span class="kw">const</span> api = <span class="kw">new</span> <span class="t">Client</span>({
  baseUrl: <span class="s">'https://api.example.com'</span>,
  version, <span class="c">// sent as Api-Version on every request</span>
  token: () =&gt; auth.token,
});

<span class="kw">const</span> { data: orders } = <span class="kw">await</span> api.<span class="f">call</span>(getV1Orders, {
  query: (q) =&gt; q.<span class="f">include</span>(<span class="s">'customer'</span>)
    .<span class="f">filter</span>(<span class="s">'status'</span>, <span class="s">'in'</span>, [<span class="s">'paid'</span>, <span class="s">'shipped'</span>])
    .<span class="f">sort</span>(<span class="s">'-total_cents'</span>),
});

orders[<span class="n">0</span>]?.customer?.full_name; <span class="c">// string | undefined</span></pre>
    </section>

    <section class="container">
      <h2 class="section-title">Pick a way in</h2>
      <div class="grid three">
        <a v-for="p in paths" :key="p.title" class="card path" :href="withBase(p.link)">
          <span class="card-title">{{ p.title }}</span>
          <span class="card-text">{{ p.text }}</span>
        </a>
      </div>
    </section>
  </div>
</template>

<style scoped>
.fs-home {
  padding-bottom: 24px;
}
.container {
  max-width: 1152px;
  margin-left: auto;
  margin-right: auto;
  padding: 0 24px;
}
section + section {
  margin-top: 96px;
}

.hero {
  display: grid;
  grid-template-columns: minmax(0, 1.05fr) minmax(0, 1fr);
  gap: 48px;
  align-items: center;
  padding-top: 72px;
}
.pill {
  display: inline-block;
  margin: 0 0 20px;
  padding: 3px 12px;
  border-radius: 999px;
  font-size: 13px;
  font-weight: 500;
  color: var(--vp-c-brand-1);
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--vp-c-brand-1) 35%, transparent);
}
h1 {
  margin: 0 0 20px;
  font-size: clamp(40px, 6vw, 60px);
  line-height: 1.04;
  font-weight: 800;
  letter-spacing: -0.035em;
  text-wrap: balance;
  color: var(--vp-c-text-1);
}
h1 em {
  font-style: normal;
  color: var(--vp-c-brand-1);
}
.lead {
  margin: 0 0 28px;
  max-width: 34em;
  font-size: 18px;
  line-height: 1.6;
  color: var(--vp-c-text-2);
  text-wrap: pretty;
}
.actions {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
}
.stack-switch {
  display: inline-flex;
  gap: 4px;
  margin-top: 20px;
  padding: 3px;
  border-radius: 999px;
  box-shadow: inset 0 0 0 1px var(--vp-c-divider);
}
.stack-switch button {
  padding: 4px 14px;
  border-radius: 999px;
  font-size: 13px;
  font-weight: 500;
  color: var(--vp-c-text-2);
}
.stack-switch button.active {
  color: var(--vp-c-white);
  background: var(--vp-c-brand-1);
}
.btn {
  display: inline-block;
  padding: 10px 20px;
  border-radius: 10px;
  font-weight: 600;
  font-size: 15px;
  color: var(--vp-c-text-1);
  box-shadow: inset 0 0 0 1px var(--vp-c-divider);
  text-decoration: none;
  transition: background-color 0.15s;
}
.btn:hover {
  background: var(--vp-c-default-soft);
}
.btn.primary {
  background: var(--vp-button-brand-bg);
  color: var(--vp-button-brand-text);
  box-shadow: none;
}
.btn.primary:hover {
  background: var(--vp-button-brand-hover-bg);
}
.install {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  margin-top: 24px;
  padding: 8px 8px 8px 14px;
  border-radius: 10px;
  font-family: var(--vp-font-family-mono);
  font-size: 14px;
  color: var(--vp-c-text-1);
  background: var(--vp-c-bg-soft);
  cursor: pointer;
}
.install .prompt {
  color: var(--vp-c-text-3);
}
.install .copy {
  margin-left: 6px;
  padding: 2px 8px;
  border-radius: 6px;
  font-family: var(--vp-font-family-base);
  font-size: 12px;
  color: var(--vp-c-text-2);
  box-shadow: inset 0 0 0 1px var(--vp-c-divider);
}

/* The hero's code window is dark in both themes. */
.window,
.panel {
  --code-bg: #1c1326;
  --code-fg: #f6eefb;
  --code-muted: #b3a6c0;
}
.window {
  border-radius: 14px;
  background: var(--code-bg);
  box-shadow: 0 24px 60px -24px rgba(124, 58, 237, 0.45), 0 0 0 1px rgba(124, 58, 237, 0.25);
  overflow: hidden;
}
.window-bar {
  display: flex;
  align-items: center;
  gap: 16px;
  padding: 10px 14px;
  border-bottom: 1px solid #2e2340;
}
.dots {
  display: flex;
  gap: 6px;
}
.dots i {
  width: 10px;
  height: 10px;
  border-radius: 50%;
  background: #3a2d4d;
}
.tabs {
  display: flex;
  gap: 4px;
}
.tabs button {
  padding: 4px 10px;
  border-radius: 7px;
  font-size: 13px;
  font-weight: 500;
  color: var(--code-muted);
}
.tabs button:hover {
  color: var(--code-fg);
}
.tabs button.active {
  color: var(--code-fg);
  background: #2e2340;
}
.tabs button:focus-visible,
.install:focus-visible {
  outline: 2px solid var(--vp-c-brand-1);
  outline-offset: 2px;
}
.code {
  margin: 0;
  padding: 18px 20px;
  font-family: var(--vp-font-family-mono);
  font-size: 13px;
  line-height: 1.65;
  color: var(--code-fg);
  background: var(--code-bg);
  overflow-x: auto;
}
.code .c { color: var(--code-muted); }
.code .k { color: #c4b5fd; }
.code .s { color: #fdba74; }
.code .kw { color: #f0abfc; }
.code .t { color: #fde68a; }
.code .v { color: #c4b5fd; }
.code .f { color: #93c5fd; }
.code .n { color: #fdba74; }
.code .hl {
  color: #1c1326;
  background: #ff6a33;
  border-radius: 4px;
  padding: 0 3px;
}
.window-note {
  margin: 0;
  padding: 12px 20px 16px;
  font-size: 14px;
  color: var(--code-muted);
  border-top: 1px solid #2e2340;
}
.window-note code {
  font-family: var(--vp-font-family-mono);
  color: var(--code-fg);
}

.section-title {
  margin: 0 0 12px;
  font-size: clamp(26px, 3.4vw, 34px);
  line-height: 1.15;
  font-weight: 800;
  letter-spacing: -0.025em;
  text-wrap: balance;
  color: var(--vp-c-text-1);
}
.section-lead {
  margin: 0 0 28px;
  max-width: 40em;
  font-size: 16px;
  line-height: 1.65;
  color: var(--vp-c-text-2);
  text-wrap: pretty;
}
.section-lead code,
.ticks code {
  font-family: var(--vp-font-family-mono);
  font-size: 0.9em;
  color: var(--vp-code-color);
  background: var(--vp-code-bg);
  padding: 2px 5px;
  border-radius: 5px;
}

.grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 16px;
}
.card {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 22px;
  border-radius: 14px;
  background: var(--vp-c-bg-soft);
  text-decoration: none;
  transition: box-shadow 0.15s, transform 0.15s;
}
.card:hover {
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--vp-c-brand-1) 50%, transparent);
}
.card-title {
  font-size: 16px;
  font-weight: 700;
  color: var(--vp-c-text-1);
}
.card-text {
  font-size: 14px;
  line-height: 1.6;
  color: var(--vp-c-text-2);
}
.card.path .card-title::after {
  content: ' →';
  color: var(--vp-c-brand-1);
}

.showcase {
  display: grid;
  grid-template-columns: minmax(0, 0.7fr) minmax(0, 1.3fr);
  gap: 48px;
  align-items: center;
}
.showcase.reverse {
  grid-template-columns: minmax(0, 1.3fr) minmax(0, 0.7fr);
}
.showcase.reverse > div {
  order: 2;
}
.panel {
  border-radius: 14px;
  font-size: 12px;
  padding: 18px;
}
.ticks {
  margin: 0 0 24px;
  padding: 0;
  list-style: none;
  display: grid;
  gap: 10px;
  color: var(--vp-c-text-2);
  font-size: 15px;
}
.ticks li {
  position: relative;
  padding-left: 22px;
}
.ticks li::before {
  content: '';
  position: absolute;
  left: 2px;
  top: 8px;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--fs-orange);
}
.more {
  font-weight: 600;
  color: var(--vp-c-brand-1);
  text-decoration: none;
}
.more::after {
  content: ' →';
}
.more:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}

@media (max-width: 960px) {
  .hero,
  .showcase,
  .showcase.reverse {
    grid-template-columns: minmax(0, 1fr);
    gap: 32px;
  }
  .showcase.reverse > div {
    order: 0;
  }
  .grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  section + section {
    margin-top: 72px;
  }
}
@media (max-width: 640px) {
  .hero {
    padding-top: 40px;
  }
  .grid {
    grid-template-columns: minmax(0, 1fr);
  }
  .install {
    font-size: 12px;
  }
}
</style>
