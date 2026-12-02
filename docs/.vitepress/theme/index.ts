import DefaultTheme from 'vitepress/theme';
import type { Theme } from 'vitepress';
import { h } from 'vue';
import '@fontsource-variable/plus-jakarta-sans';
import '@fontsource-variable/geist-mono';
import './style.css';
import Home from './components/Home.vue';
import VersionBadge from './components/VersionBadge.vue';

export default {
  extends: DefaultTheme,
  Layout: () => h(DefaultTheme.Layout, null, { 'nav-bar-title-after': () => h(VersionBadge) }),
  enhanceApp({ app }) {
    app.component('Home', Home);
  },
} satisfies Theme;
