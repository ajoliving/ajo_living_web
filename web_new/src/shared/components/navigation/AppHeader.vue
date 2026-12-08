<!--
 * 全域頂部導航。
 * 1. 嚴格對齊 HTML 設計稿 chrome.html 的 .nav 結構與樣式。
 * 2. 按登入態輸出公開入口、會員入口與通知中心鈴鐺。
 * 3. 整合主題、語系切換按鈕與登入入口；主題選擇器只在開放的主題環境顯示。
 * 4. 保留 mobile 側邊抽屜與底部主入口。
-->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { RouterLink, useRoute, useRouter } from 'vue-router';
import { useI18n } from 'vue-i18n';

import AppIcon, { type IconName } from '@/shared/components/base/AppIcon.vue';
import { type AppLocale, usePreferenceStore } from '@/stores/preferences';
import { useSessionStore } from '@/stores/session';
import { isThemePickerEnabled } from '@/utils/feature_flags';
import { SELECTABLE_THEME_NAMES, getThemeOption, selectableThemeLabel, type AppThemeName } from '@/utils/theme';
import themeIconsUrl from './theme_icons.svg?no-inline';

interface NavigationItem {
  key: string;
  to: string;
  label: string;
  match: string[];
  icon?: IconName;
  requiresAuth?: boolean;
  requiresStaff?: boolean;
}

const route = useRoute();
const router = useRouter();
const { t } = useI18n();
const isShopRoute = computed(() => route.meta?.brandTitleKey === 'shop.title');
const preferenceStore = usePreferenceStore();
const sessionStore = useSessionStore();
const themeMenuOpen = ref(false);
const themePickerEnabled = computed(() => isThemePickerEnabled());
const selectableThemes = SELECTABLE_THEME_NAMES.map((name) => getThemeOption(name));
const activeTheme = computed(() => getThemeOption(preferenceStore.theme));

// 1. 主題入口與選單共用太陽、水星軌道及月亮圖示。
const themeIconId = (theme: AppThemeName): 'sun' | 'orbit' | 'moon' =>
  theme === 'night' ? 'moon' : theme === 'cyan' ? 'orbit' : 'sun';

const mobileDrawerOpen = computed({
  get: () => preferenceStore.mobile_menu_open,
  set: (value: boolean) => {
    preferenceStore.setMobileMenuOpen(value);
  },
});
const accountPath = computed(() => (sessionStore.isAuthenticated ? '/profile' : '/login'));
const localeToggleLabel = computed(() =>
  preferenceStore.locale === 'zh-HK'
    ? t('common.locale.enShort')
    : t('common.locale.zhHkShort'),
);
const isNavigationItemVisible = (item: NavigationItem): boolean => {
  if (item.requiresAuth && !sessionStore.isAuthenticated) {
    return false;
  }

  if (item.requiresStaff && !sessionStore.currentUser.is_staff) {
    return false;
  }

  return true;
};

// 1. 建立主導航入口
const allPrimaryNavigationItems = computed<NavigationItem[]>(() => [
  { key: 'home', to: '/', label: t('nav.home'), match: ['/'] },
  { key: 'listing', to: '/properties', label: t('nav.properties'), match: ['/properties'] },
  { key: 'service', to: '/serviced-residences', label: t('nav.servicedResidences'), match: ['/serviced-residence', '/serviced-residences'] },
  { key: 'market', to: '/furniture', label: t('nav.furniture'), match: ['/furniture'] },
  { key: 'offers', to: '/supermarket-offers', label: t('nav.combinedOffers'), match: ['/offers', '/supermarket-offers'] },
  { key: 'shop', to: '/shop', label: t('shop.title'), match: ['/shop'] },
  { key: 'payment', to: '/payments', label: t('nav.ajoPay'), match: ['/payments'], requiresAuth: true },
  { key: 'affairs', to: '/building', label: t('nav.building'), match: ['/building'], requiresAuth: true },
  { key: 'profile', to: '/profile', label: t('nav.memberCenter'), match: ['/profile', '/account'], requiresAuth: true },
  { key: 'management', to: '/account/marketplace/management', label: t('nav.marketplaceManagement'), match: ['/account/marketplace/management'], requiresAuth: true, requiresStaff: true },
  { key: 'trend', to: '/trend', label: t('nav.trend'), match: ['/trend'] },
]);
const primaryNavigationItems = computed<NavigationItem[]>(() =>
  allPrimaryNavigationItems.value.filter(isNavigationItemVisible),
);

// 2. mobile 全屏導航項
const mobileNavigationItems = computed<NavigationItem[]>(() => [
  ...primaryNavigationItems.value,
  ...(
    sessionStore.isAuthenticated
      ? [{ key: 'notification', to: '/notifications', label: t('nav.notifications'), match: ['/notifications', '/account/notifications'] }]
      : [{ key: 'login', to: '/login', label: t('nav.login'), match: ['/login'] }]
  ),
]);

// 3. 底部導航入口
const bottomNavigationItems = computed<NavigationItem[]>(() => {
  if (route.path === '/') {
    return [
      { key: 'home', to: '/', label: t('nav.home'), match: ['/'], icon: 'home' },
      { key: 'listing', to: '/properties', label: t('nav.propertiesShort'), match: ['/properties'], icon: 'building' },
      { key: 'access', to: '/building?tab=access', label: t('home.dashboard.shortcuts.access'), match: [], icon: 'lock' },
      { key: 'affairs', to: '/building', label: t('home.dashboard.shortcuts.building'), match: ['/building'], icon: 'shield' },
      { key: 'conversations', to: '/notifications?tab=conversations', label: t('home.dashboard.shortcuts.conversations'), match: ['/notifications'], icon: 'message' },
    ];
  }
  const items: NavigationItem[] = [
    { key: 'home', to: '/', label: t('nav.home'), match: ['/'], icon: 'home' },
    { key: 'listing', to: '/properties', label: t('nav.propertiesShort'), match: ['/properties'], icon: 'building' },
    { key: 'market', to: '/furniture', label: t('nav.furniture'), match: ['/furniture'], icon: 'table' },
    { key: 'offers', to: '/supermarket-offers', label: t('nav.offersShort'), match: ['/offers', '/supermarket-offers'], icon: 'dollar-sign' },
    { key: 'notification', to: '/notifications', label: t('nav.notifications'), match: ['/notifications', '/account/notifications'], icon: 'bell', requiresAuth: true },
    {
      key: 'profile',
      to: accountPath.value,
      label: sessionStore.isAuthenticated ? t('nav.myShort') : t('nav.login'),
      match: ['/profile', '/account', '/login'],
      icon: 'user',
    },
  ];

  return items.filter(isNavigationItemVisible);
});

// 4. 判斷目前路由是否命中導航項
const isRouteActive = (item: NavigationItem): boolean => {
  if (item.key === 'profile') {
    return (
      route.path === '/login' ||
      route.path === '/profile' ||
      (
        route.path.startsWith('/account') &&
        !route.path.startsWith('/account/marketplace') &&
        route.path !== '/account/notifications'
      )
    );
  }
  if (item.key === 'management') {
    return route.path.startsWith('/account/marketplace/management');
  }
  return item.match.some((path) => (path === '/' ? route.path === '/' : route.path.startsWith(path)));
};

// 5. 通知中心鈴鐺活躍狀態
const isNotificationActive = computed(() =>
  route.path.startsWith('/notifications') || route.path === '/account/notifications',
);

// 6. 切換繁中與 English 語系
const handleLocaleToggle = (): void => {
  const nextLocale: AppLocale = preferenceStore.locale === 'zh-HK' ? 'en' : 'zh-HK';
  preferenceStore.setLocale(nextLocale);
};

// 7. 套用選定主題並收起選單
const handleThemeChange = (theme: AppThemeName): void => {
  preferenceStore.setTheme(theme);
  themeMenuOpen.value = false;
};

// 7.1 手機端直接輪換可選主題
const handleMobileThemeToggle = (): void => {
  const currentIndex = SELECTABLE_THEME_NAMES.indexOf(preferenceStore.theme);
  const nextTheme = SELECTABLE_THEME_NAMES[(currentIndex + 1) % SELECTABLE_THEME_NAMES.length];
  if (nextTheme) {
    handleThemeChange(nextTheme);
  }
};

// 8. 執行帳戶入口操作
const handleAccountAction = async (): Promise<void> => {
  mobileDrawerOpen.value = false;
  await router.push(accountPath.value);
};

// 9. 執行登出
const handleSignOut = async (): Promise<void> => {
  mobileDrawerOpen.value = false;
  await sessionStore.signOut();
  await router.push('/login');
};

// 10. 路由切換時收起 mobile 導航與主題選單
watch(
  () => route.fullPath,
  () => {
    mobileDrawerOpen.value = false;
    themeMenuOpen.value = false;
  },
);
</script>

<template>
  <nav
    id="mainNav"
    class="nav"
  >
    <button
      type="button"
      class="hamburger"
      :aria-label="t('nav.menu')"
      @click="mobileDrawerOpen = true"
    >
      <span></span>
      <span></span>
      <span></span>
    </button>

    <!-- logo -->
    <RouterLink
      :to="isShopRoute ? '/shop' : '/'"
      class="nav-logo"
    >
      <template v-if="isShopRoute">{{ t('shop.title') }}</template>
      <template v-else>AJO<span class="nav-logo__suffix"> LIVING</span></template>
    </RouterLink>

    <!-- 主導航連結 -->
    <div class="nav-links">
      <RouterLink
        v-for="item in primaryNavigationItems"
        :key="item.key"
        :to="item.to"
        class="nl"
        :class="{ on: isRouteActive(item) }"
      >
        {{ item.label }}
      </RouterLink>
      <RouterLink
        v-if="sessionStore.isAuthenticated"
        to="/notifications"
        class="nl nav-bell"
        :class="{ on: isNotificationActive }"
        :aria-label="t('nav.notifications')"
        :title="t('nav.notifications')"
      >
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M18 8a6 6 0 0 0-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9"></path>
          <path d="M10 21h4"></path>
        </svg>
        <span class="nav-bell-dot"></span>
      </RouterLink>
    </div>

    <!-- 右側區域 -->
    <div class="nav-r">
      <div
        v-if="themePickerEnabled"
        class="theme-picker"
      >
        <button
          type="button"
          class="theme-toggle"
          :aria-label="t('common.theme.selector')"
          :title="t('common.theme.selector')"
          :aria-expanded="themeMenuOpen"
          @click="themeMenuOpen = !themeMenuOpen"
        >
          <svg
            class="theme-toggle-icon"
            :class="{ 'theme-toggle-moon': preferenceStore.theme === 'night' }"
            :style="activeTheme.appearance === 'night' ? undefined : { color: activeTheme.primary }"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.8"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
            focusable="false"
          >
            <use :href="`${themeIconsUrl}#${themeIconId(preferenceStore.theme)}`" />
          </svg>
        </button>
        <div
          v-if="themeMenuOpen"
          class="theme-menu"
          role="menu"
          :aria-label="t('common.theme.selector')"
        >
          <button
            v-for="theme in selectableThemes"
            :key="theme.value"
            type="button"
            class="theme-choice"
            :class="{ 'theme-choice--active': preferenceStore.theme === theme.value }"
            role="menuitemradio"
            :aria-checked="preferenceStore.theme === theme.value"
            @click="handleThemeChange(theme.value)"
          >
            <svg
              class="theme-choice-mark"
              :style="theme.appearance === 'night' ? undefined : { color: theme.primary }"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="1.8"
              stroke-linecap="round"
              stroke-linejoin="round"
              aria-hidden="true"
              focusable="false"
            >
              <use :href="`${themeIconsUrl}#${themeIconId(theme.value)}`" />
            </svg>
            {{ t(selectableThemeLabel(theme.value)) }}
          </button>
        </div>
      </div>
      <button
        type="button"
        class="nav-login"
        :class="{ 'nav-login--icon': sessionStore.isAuthenticated }"
        :aria-label="sessionStore.isAuthenticated ? t('nav.memberCenter') : t('nav.login')"
        :title="sessionStore.isAuthenticated ? t('nav.memberCenter') : t('nav.login')"
        @click="handleAccountAction"
      >
        <AppIcon
          v-if="sessionStore.isAuthenticated"
          name="user"
          :size="18"
          :stroke-width="2"
        />
        <span v-else>{{ t('nav.login') }}</span>
      </button>
    </div>
    <button
      type="button"
      class="locale-toggle"
      :aria-label="t('common.action.switchLanguage')"
      @click="handleLocaleToggle"
    >
      {{ localeToggleLabel }}
    </button>
    <button
      v-if="themePickerEnabled"
      type="button"
      class="mobile-theme-toggle"
      :aria-label="t('common.theme.selector')"
      :title="t('common.theme.selector')"
      @click="handleMobileThemeToggle"
    >
      <svg
        class="theme-toggle-icon"
        :class="{ 'theme-toggle-moon': preferenceStore.theme === 'night' }"
        :style="activeTheme.appearance === 'night' ? undefined : { color: activeTheme.primary }"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="1.8"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
        focusable="false"
      >
        <use :href="`${themeIconsUrl}#${themeIconId(preferenceStore.theme)}`" />
      </svg>
    </button>
    <RouterLink
      v-if="!sessionStore.isAuthenticated"
      to="/login"
      class="mobile-login"
    >
      {{ t('nav.login') }}
    </RouterLink>
  </nav>

  <div class="scroll-progress"></div>
  <div class="toast-container"></div>

  <Teleport to="body">
    <transition name="drawer-fade">
      <div
        v-if="mobileDrawerOpen"
        class="mobile-menu"
        @click.self="mobileDrawerOpen = false"
      >
        <aside
          class="mobile-menu-panel"
          role="dialog"
          aria-modal="true"
          aria-labelledby="mobile-menu-title"
        >
          <div class="mobile-menu-header">
            <RouterLink
              id="mobile-menu-title"
              :to="isShopRoute ? '/shop' : '/'"
              class="mobile-menu-logo"
            >
              {{ isShopRoute ? t('shop.title') : 'AJO LIVING' }}
            </RouterLink>
            <button
              type="button"
              class="mobile-close"
              :aria-label="t('common.action.close')"
              @click="mobileDrawerOpen = false"
            >
              <svg viewBox="0 0 24 24"><path d="M6 6l12 12M18 6l-12 12"/></svg>
            </button>
          </div>

          <nav class="mobile-menu-body">
            <RouterLink
              v-for="item in mobileNavigationItems"
              :key="item.key"
              :to="item.to"
              class="mnl"
              :class="{ on: isRouteActive(item) }"
            >
              {{ item.label }}
            </RouterLink>
          </nav>

          <div
            v-if="sessionStore.isAuthenticated"
            class="mobile-menu-footer"
          >
            <button
              type="button"
              class="mobile-menu-signout"
              @click="handleSignOut"
            >
              {{ t('common.action.signOut') }}
            </button>
          </div>
        </aside>
      </div>
    </transition>
  </Teleport>

  <nav class="bottom-nav">
    <RouterLink
      v-for="item in bottomNavigationItems"
      :key="item.key"
      :to="item.to"
      class="bnav-item"
      :class="{ on: isRouteActive(item) }"
    >
      <span class="bnav-icon">
        <AppIcon
          v-if="item.icon"
          :name="item.icon"
          :size="22"
          :stroke-width="2"
        />
      </span>
      {{ item.label }}
    </RouterLink>
  </nav>
</template>

<style scoped>
/*
 * 樣式嚴格對齊 HTML 設計稿 .nav / .nav-logo / .nav-links / .nl / .nav-bell /
 * .nav-r / .nav-login / .locale-toggle / .hamburger / .mobile-menu /
 * .mobile-menu-panel /
 * .mobile-menu-header / .mobile-menu-logo / .mobile-close / .mobile-menu-body /
 * .mnl / .mobile-menu-footer / .bottom-nav / .bnav-item / .bnav-icon /
 * .scroll-progress / .toast-container，使用原生 CSS 變數名。
 */

.nav {
  height: var(--nav-h);
  background: var(--sur);
  border-bottom: 1px solid var(--bdr);
  padding: 0 var(--sp-5);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--sp-2);
  position: sticky;
  top: 0;
  z-index: 30;
  box-shadow: var(--shadow-sm);
}

/* logo */
.nav-logo {
  font-family: var(--font-serif);
  font-size: 14px;
  letter-spacing: 2px;
  color: var(--ink);
  border-bottom: 2px solid var(--brand);
  padding-bottom: 1px;
  flex-shrink: 0;
  cursor: pointer;
  background: none;
  border-top: none;
  border-left: none;
  border-right: none;
  text-decoration: none;
}

/* 主導航連結容器 */
.nav-links {
  display: flex;
  flex: 1;
  justify-content: center;
  overflow: hidden;
}

/* 單個導航項 */
.nl {
  font-family: inherit;
  font-size: var(--text-sm);
  color: var(--ink-3);
  padding: 0 10px;
  height: var(--nav-h);
  border-bottom: 2px solid transparent;
  cursor: pointer;
  background: none;
  border: none;
  transition: color 0.15s;
  white-space: nowrap;
  text-decoration: none;
  display: flex;
  align-items: center;
}

.nl:hover {
  color: var(--ink);
}

.nl.on {
  color: var(--brand);
  border-bottom-color: var(--brand);
  font-weight: 500;
}

/* 通知中心鈴鐺 */
.nav-bell {
  position: relative;
  width: 34px;
  padding: 0;
  justify-content: center;
  color: var(--ink-3);
}

.nav-bell svg {
  width: 19px;
  height: 19px;
  stroke: currentColor;
  stroke-width: 1.8;
  fill: none;
  stroke-linecap: round;
  stroke-linejoin: round;
}

.nav-bell-dot {
  position: absolute;
  top: 10px;
  right: 6px;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: #e52b54;
}

.nav-bell:hover,
.nav-bell.on {
  color: var(--ink);
}

/* 右側區域 */
.nav-r {
  display: flex;
  align-items: center;
  gap: var(--sp-2);
  font-size: 11px;
  color: var(--ink-3);
  flex-shrink: 0;
}

.theme-picker {
  position: relative;
}

.theme-toggle {
  display: inline-flex;
  width: 34px;
  height: 34px;
  align-items: center;
  justify-content: center;
  border: 0;
  border-radius: 50%;
  background: transparent;
  color: var(--ink);
  cursor: pointer;
  padding: 0;
}

.theme-toggle:hover {
  color: var(--brand);
}

.theme-menu {
  position: absolute;
  z-index: 40;
  top: calc(100% + 10px);
  right: 0;
  display: grid;
  width: 168px;
  gap: 4px;
  border: 1px solid var(--bdr);
  border-radius: 8px;
  background: var(--sur);
  box-shadow: var(--shadow-md);
  padding: 8px;
}

.theme-choice {
  display: flex;
  min-height: 34px;
  align-items: center;
  gap: 8px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: var(--ink);
  cursor: pointer;
  font: inherit;
  font-size: 12px;
  font-weight: 700;
  padding: 0 8px;
  text-align: left;
}

.theme-choice:hover,
.theme-choice--active {
  background: var(--sur-2);
}

.theme-choice-mark {
  width: 18px;
  height: 18px;
  flex: 0 0 18px;
}

.theme-toggle-icon {
  width: 20px;
  height: 20px;
  flex: 0 0 20px;
}

.theme-toggle-moon {
  color: #fff;
  filter: drop-shadow(0 0 1px rgb(0 0 0 / 0.45));
}

.theme-menu-title {
  margin: 0 0 8px;
  color: var(--ink-3);
  font-size: 10px;
  font-weight: 700;
  line-height: 1.2;
}

.theme-menu-title + .theme-grid {
  margin-bottom: 14px;
}

.theme-group {
  margin-bottom: 10px;
}

.theme-group-title {
  margin: 0 0 6px;
  color: var(--ink-4);
  font-size: 9px;
  font-weight: 700;
  line-height: 1.2;
}

.theme-grid {
  display: grid;
  grid-template-columns: repeat(10, 1fr);
  gap: 6px;
}

.theme-swatch {
  display: inline-flex;
  width: 17px;
  height: 17px;
  align-items: center;
  justify-content: center;
  border: 0;
  border-radius: 50%;
  background: transparent;
  cursor: pointer;
  padding: 0;
}

.theme-swatch span {
  display: block;
  width: 13px;
  height: 13px;
  border-radius: 50%;
  background: var(--theme-swatch);
}

.theme-swatch:hover span {
  transform: scale(1.12);
}

.theme-swatch--active {
  outline: 1px solid var(--ink);
  outline-offset: 2px;
}

.nav-r span {
  cursor: pointer;
  white-space: nowrap;
}

.nav-r span:hover {
  color: var(--black);
}

.nav-login {
  background: var(--accent);
  color: var(--white);
  border: none;
  padding: 5px 11px;
  font-size: 11px;
  cursor: pointer;
  font-family: inherit;
  border-radius: 2px;
  white-space: nowrap;
  transition: background 0.15s ease;
}

.nav-login--icon {
  width: 34px;
  height: 34px;
  border-radius: 999px;
  background: transparent;
  padding: 0;
  color: var(--ink);
  transition:
    color 0.18s ease,
    transform 0.18s ease;
}

.nav-login--icon :deep(svg) {
  display: block;
}

.nav-login:hover {
  background: var(--brand-dark);
}

.nav-login--icon:hover {
  background: transparent;
  color: var(--brand);
  transform: translateY(-1px);
}

/* 語系切換按鈕 */
.locale-toggle {
  display: inline-flex;
  min-width: 40px;
  height: 34px;
  align-items: center;
  justify-content: center;
  border: none;
  border-radius: var(--r-md);
  background: var(--sur);
  color: var(--ink);
  cursor: pointer;
  padding: 0 8px;
  font: inherit;
  font-size: 11px;
  font-weight: 700;
}

.locale-toggle:hover {
  color: var(--brand);
}

.mobile-login,
.mobile-theme-toggle {
  display: none;
}

/* mobile 漢堡按鈕（桌面隱藏） */
.hamburger {
  display: none;
  flex-direction: column;
  gap: 4px;
  cursor: pointer;
  padding: 6px;
  border: none;
  background: none;
}

.hamburger span {
  display: block;
  width: 18px;
  height: 1.5px;
  background: var(--black);
}

/* mobile 側邊抽屜 */
.mobile-menu {
  position: fixed;
  z-index: 100;
  inset: 0;
  background: rgb(0 0 0 / 0.48);
}

.mobile-menu-panel {
  display: flex;
  width: min(76vw, 336px);
  height: 100%;
  flex-direction: column;
  background: var(--sur);
  box-shadow: 12px 0 28px rgb(0 0 0 / 0.18);
  will-change: transform;
}

.mobile-menu-header {
  display: flex;
  height: var(--nav-h);
  align-items: center;
  justify-content: space-between;
  border-bottom: 1px solid var(--g2);
  padding: 0 16px;
  flex-shrink: 0;
}

.mobile-menu-logo {
  display: inline-flex;
  min-height: 44px;
  align-items: center;
  font-family: var(--font-serif);
  font-size: 13px;
  letter-spacing: 2px;
  color: var(--ink);
  text-decoration: none;
}

.mobile-close {
  display: inline-flex;
  width: 32px;
  height: 32px;
  align-items: center;
  justify-content: center;
  background: none;
  border: none;
  color: var(--ink);
  cursor: pointer;
}

.mobile-close svg {
  width: 18px;
  height: 18px;
  stroke: currentColor;
  stroke-width: 2;
  fill: none;
  stroke-linecap: round;
}

.mobile-menu-body {
  flex: 1;
  overflow-y: auto;
}

.mnl {
  display: block;
  width: 100%;
  text-align: left;
  font-size: 15px;
  color: var(--ink);
  padding: 16px 20px;
  border: none;
  border-bottom: 1px solid var(--g1);
  background: none;
  font-family: inherit;
  cursor: pointer;
  text-decoration: none;
}

.mnl.on {
  color: var(--brand);
  font-weight: 600;
}

.mobile-menu-footer {
  display: grid;
  gap: 12px;
  border-top: 1px solid var(--g2);
  padding: 16px 20px;
}

.mobile-menu-signout {
  height: 40px;
  border: 1px solid var(--bdr);
  border-radius: var(--r-md);
  background: var(--sur-2);
  color: var(--ink);
  cursor: pointer;
  font: inherit;
  font-weight: 600;
}

/* 底部導航欄（桌面隱藏） */
.bottom-nav {
  display: none;
}

/* 滾動進度條 */
.scroll-progress {
  position: fixed;
  top: var(--nav-h);
  left: 0;
  height: 2px;
  background: var(--brand);
  z-index: 25;
  transition: width 0.1s;
  width: 0%;
}

/* 全域 toast 容器 */
.toast-container {
  position: fixed;
  bottom: 70px;
  left: 50%;
  transform: translateX(-50%);
  z-index: 300;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  pointer-events: none;
}

.drawer-fade-enter-active,
.drawer-fade-leave-active {
  transition: opacity 0.18s ease;
}

.drawer-fade-enter-active .mobile-menu-panel,
.drawer-fade-leave-active .mobile-menu-panel {
  transition: transform 0.22s ease;
}

.drawer-fade-enter-from,
.drawer-fade-leave-to {
  opacity: 0;
}

.drawer-fade-enter-from .mobile-menu-panel,
.drawer-fade-leave-to .mobile-menu-panel {
  transform: translateX(-100%);
}

@media (min-width: 1024px) and (max-width: 1279px) {
  .nav-links {
    display: none;
  }

  .hamburger {
    display: inline-flex;
    width: 40px;
    height: 40px;
    align-items: center;
    justify-content: center;
    border-radius: 999px;
  }

  .nav-r {
    margin-left: auto;
  }
}

@media (max-width: 1023px) {
  .nav-links,
  .nav-r {
    display: none;
  }

  .nav {
    height: calc(var(--nav-h) + var(--app-safe-top));
    justify-content: flex-start;
    padding: var(--app-safe-top) max(14px, calc(14px + var(--app-safe-right))) 0 max(14px, calc(14px + var(--app-safe-left)));
  }

  .nav-logo {
    position: absolute;
    z-index: 1;
    left: 50%;
    transform: translateX(-50%);
    font-size: 13px;
    border-bottom: none;
    padding-bottom: 0;
  }

  .locale-toggle,
  .mobile-login,
  .mobile-theme-toggle,
  .hamburger {
    width: 44px;
    height: 44px;
  }

  .locale-toggle {
    order: 1;
    margin-left: auto;
    border: none;
    background: transparent;
    border-radius: 999px;
    padding: 0;
  }

  .mobile-login {
    order: 3;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    color: var(--brand);
    font-size: 13px;
    font-weight: 700;
    text-decoration: none;
  }

  .mobile-theme-toggle {
    order: 2;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    border: 0;
    background: transparent;
    padding: 0;
    cursor: pointer;
  }

  .locale-toggle:hover {
    color: var(--brand);
  }

  .mobile-login:hover {
    color: var(--brand-dark);
  }

  .hamburger {
    order: 0;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    border-radius: 999px;
  }

  .bottom-nav {
    position: fixed;
    z-index: 20;
    right: 0;
    bottom: 0;
    left: 0;
    display: flex;
    height: calc(var(--app-mobile-bottom-nav-height) + var(--app-safe-bottom));
    align-items: center;
    justify-content: space-around;
    border-top: 1px solid var(--bdr);
    background: var(--sur);
    padding: 6px max(8px, var(--app-safe-right)) calc(6px + var(--app-safe-bottom)) max(8px, var(--app-safe-left));
    box-shadow: 0 -8px 24px rgba(0, 0, 0, 0.08);
  }

  .bnav-item {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 3px;
    min-width: 0;
    min-height: 52px;
    border-radius: 12px;
    font-size: 10px;
    font-weight: 700;
    color: var(--g4);
    cursor: pointer;
    border: none;
    background: none;
    font-family: inherit;
    flex: 1;
    padding: 4px 0;
    text-decoration: none;
    transition:
      background 0.15s ease,
      color 0.15s ease;
  }

  .bnav-icon {
    display: inline-flex;
    width: 24px;
    height: 24px;
    align-items: center;
    justify-content: center;
  }

  .bnav-item.on {
    background: var(--brand-light);
    color: var(--brand);
  }

  .mobile-menu-panel {
    box-sizing: border-box;
    padding-top: var(--app-safe-top);
    padding-right: var(--app-safe-right);
    padding-bottom: var(--app-safe-bottom);
    padding-left: var(--app-safe-left);
  }

  .mobile-menu-header {
    height: var(--nav-h);
    padding: 0 16px;
  }

  .mobile-close {
    width: 44px;
    height: 44px;
  }

  .mobile-menu-body {
    display: grid;
    align-content: start;
    gap: 8px;
    padding: 12px 16px;
  }

  .mnl {
    min-height: 48px;
    border: 1px solid var(--bdr);
    border-radius: 8px;
    padding: 13px 14px;
  }

  .mnl.on {
    border-color: var(--brand-mid);
    background: var(--brand-light);
  }

  .mobile-menu-footer {
    padding: 14px 16px;
  }

  .mobile-menu-signout {
    height: 46px;
  }

  .scroll-progress {
    top: var(--app-header-offset);
  }

  .toast-container {
    right: 16px;
    bottom: calc(var(--app-mobile-content-bottom) + 12px);
    left: 16px;
    transform: none;
  }
}

@media (max-width: 390px) {
  .nav-logo__suffix {
    display: none;
  }
}
</style>
