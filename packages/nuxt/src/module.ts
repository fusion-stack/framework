import { addImports, addPlugin, createResolver, defineNuxtModule } from '@nuxt/kit';
import { defu } from 'defu';

export interface ModuleOptions {
  /**
   * Where the browser sends requests, such as `https://api.example.com`. Leave empty to use the
   * site's own origin, such as when Nitro proxies `/v1/**` to the API.
   */
  baseUrl: string;
  /**
   * Where server-side rendering sends requests, such as an internal URL. Private: never sent to
   * the browser. Defaults to `baseUrl`.
   */
  serverBaseUrl: string;
  /** Sent as `Api-Version`. Pass the `version` the generated client exports. */
  version: string;
  /** The cookie holding the bearer token. `useApiToken()` reads and sets it. null for no token. */
  tokenCookie: string | null;
  /** Keep GET responses with an ETag in memory in the browser and revalidate them. */
  etagCache: boolean;
  /**
   * Set when the app is shown in an iframe on another site, such as a preview tool. Browsers drop
   * the default `SameSite=Lax` token cookie there, so signing in would not stick; this sets it
   * `SameSite=None; Secure; Partitioned`, kept apart for each site that embeds the app. Leave it
   * off for an app people open directly. `NUXT_PUBLIC_FUSION_STACK_EMBEDDABLE=true` turns it on.
   */
  embeddable: boolean;
}

export interface PublicRuntimeConfig {
  fusionStack: Omit<ModuleOptions, 'serverBaseUrl'>;
}

export default defineNuxtModule<ModuleOptions>({
  meta: { name: '@fusion-stack/nuxt', configKey: 'fusionStack', compatibility: { nuxt: '>=4.0.0' } },
  defaults: { baseUrl: '', serverBaseUrl: '', version: '', tokenCookie: 'fusion_stack_token', etagCache: true, embeddable: false },
  setup(options, nuxt) {
    const { resolve } = createResolver(import.meta.url);
    const { serverBaseUrl, ...shared } = options;

    // Runtime config, so NUXT_PUBLIC_FUSION_STACK_BASE_URL and NUXT_FUSION_STACK_SERVER_BASE_URL override them.
    nuxt.options.runtimeConfig.public['fusionStack'] = defu(nuxt.options.runtimeConfig.public['fusionStack'] as object | undefined, shared);
    nuxt.options.runtimeConfig['fusionStack'] = defu(nuxt.options.runtimeConfig['fusionStack'] as object | undefined, { serverBaseUrl });

    addPlugin(resolve('./runtime/plugin'));
    addImports(['useApi', 'useApiData', 'useApiToken', 'apiDataKey'].map((name) => ({ name, from: resolve('./runtime/composables') })));
    nuxt.options.build.transpile.push('@fusion-stack/client');
  },
});

declare module '@nuxt/schema' {
  interface NuxtConfig {
    fusionStack?: Partial<ModuleOptions>;
  }
  interface NuxtOptions {
    fusionStack: ModuleOptions;
  }
}
