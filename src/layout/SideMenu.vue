<script setup>
import { useRouter } from 'vue-router'
import { LogoutOutlined } from '@ant-design/icons-vue'
import {
  DashboardOutlined, GlobalOutlined, DatabaseOutlined, BlockOutlined,
  SafetyCertificateOutlined, SecurityScanOutlined, FolderOpenOutlined,
  FileTextOutlined, CodeOutlined, ScheduleOutlined,
  AppstoreOutlined, SettingOutlined
} from '@ant-design/icons-vue'
import { menuItems, markAuthChanged } from '../router'
import { useAppStore } from '../store/app'
import { logout } from '../api/auth'
import { setToken } from '../api/client'

const router = useRouter()
const { state } = useAppStore()

const icons = {
  DashboardOutlined, GlobalOutlined, DatabaseOutlined, BlockOutlined,
  SafetyCertificateOutlined, SecurityScanOutlined, FolderOpenOutlined,
  FileTextOutlined, CodeOutlined, ScheduleOutlined,
  AppstoreOutlined, SettingOutlined
}

async function onLogout() {
  try { await logout() } catch (e) { /* 会话已失效时直接跳转 */ }
  setToken('')
  markAuthChanged()
  router.replace('/login')
}
</script>

<template>
  <aside class="sidemenu" :class="{ collapsed: state.collapsed }">
    <RouterLink to="/server/overview" class="brand-logo" title="返回概览">
      <svg viewBox="0 0 64 64" class="logo-mark" aria-hidden="true">
        <defs>
          <linearGradient id="panelBrandGrad" x1="0" y1="0" x2="1" y2="1">
            <stop offset="0" style="stop-color: var(--p-brand-from)" />
            <stop offset="1" style="stop-color: var(--p-brand-to)" />
          </linearGradient>
          <linearGradient id="panelBrandSoft" x1="0" y1="0" x2="1" y2="1">
            <stop offset="0" style="stop-color: var(--p-brand-from); stop-opacity: .35" />
            <stop offset="1" style="stop-color: var(--p-brand-to); stop-opacity: .95" />
          </linearGradient>
        </defs>
        <rect x="2" y="2" width="60" height="60" rx="16" class="logo-plate" />
        <rect x="3.5" y="3.5" width="57" height="57" rx="14.5" class="logo-border" />
        <path d="M17 17 L26 17 L43 47 L34 47 Z" fill="url(#panelBrandGrad)" />
        <path d="M47 17 L38 17 L21 47 L30 47 Z" fill="url(#panelBrandSoft)" />
        <circle cx="32" cy="32" r="3.4" class="logo-core" />
      </svg>
    </RouterLink>

    <nav class="menu-list">
      <RouterLink
        v-for="item in menuItems"
        :key="item.path"
        :to="item.path"
        class="menu-item"
        :class="{ active: $route.path === item.path }"
      >
        <span class="menu-inner">
          <component :is="icons[item.icon]" class="menu-icon" />
          <span class="menu-title">{{ item.title }}</span>
        </span>
      </RouterLink>
    </nav>

    <div class="sidebar-footer">
      <button class="footer-logout" @click="onLogout">
        <LogoutOutlined />
        <span>退出登录</span>
      </button>
      <span class="footer-version">Panel · v1.4.0</span>
    </div>
  </aside>
</template>

<style scoped>
.sidemenu {
  width: var(--p-sidebar-w);
  flex: 0 0 var(--p-sidebar-w);
  background: var(--p-sidebar);
  border-right: 1px solid var(--p-border);
  color: var(--p-sidebar-text);
  display: flex;
  flex-direction: column;
  padding: 24px 16px 16px;
  overflow-y: auto;
}

.brand-logo {
  height: 106px;
  flex: 0 0 106px;
  display: flex; align-items: center; justify-content: center;
  padding: 0 0 12px;
  text-decoration: none; color: var(--p-sidebar-strong);
  transition: opacity .15s;
}
.brand-logo:hover { opacity: .85; }
.logo-mark { width: 94px; height: 94px; flex: 0 0 94px; display: block; }
.logo-plate { fill: color-mix(in srgb, var(--p-brand-from) 12%, transparent); }
.logo-border {
  fill: none;
  stroke: color-mix(in srgb, var(--p-brand-from) 38%, transparent);
  stroke-width: 1;
}
.logo-core {
  fill: var(--p-sidebar);
  stroke: url(#panelBrandGrad);
  stroke-width: 1.6;
}

.menu-list {
  flex: 1;
  display: flex; flex-direction: column;
  gap: 4px; padding: 16px 0 12px;
}
.menu-item {
  position: relative;
  display: flex; align-items: center;
  height: 41px; flex: 0 0 41px; padding: 0 10px;
  border-radius: var(--p-radius);
  color: var(--p-sidebar-text);
  text-decoration: none;
  font-size: 14px; letter-spacing: .02em; line-height: 1.5;
  white-space: nowrap;
  transition: background .15s, color .15s;
}
.menu-item:hover {
  background: var(--p-surface-hover);
  color: var(--p-sidebar-strong);
}
.menu-item.active {
  color: var(--p-nav-active-text);
  background: var(--p-nav-active);
  font-weight: 500;
}
.menu-item.active::after {
  content: ''; width: 6px; height: 6px; border-radius: 50%;
  background: var(--p-nav-active-text);
  position: absolute; right: 10px; top: 50%; transform: translateY(-50%);
}
.menu-inner {
  display: flex; align-items: center; gap: 10px;
  flex: 0 0 104px; margin: 0 auto;
}
.menu-icon { font-size: 15px; width: 16px; text-align: center; flex: 0 0 16px; }
.menu-title { flex: 1; text-align: left; }

.sidebar-footer {
  border-top: 1px solid var(--p-border);
  padding: 12px 8px 0;
  display: flex; flex-direction: column; gap: 6px;
}
.footer-logout {
  display: flex; align-items: center; gap: 10px;
  background: transparent; border: 0;
  color: var(--p-sidebar-text); font-size: 14px;
  padding: 6px 2px; cursor: pointer; text-align: left;
}
.footer-logout:hover { color: var(--p-nav-active); }
.footer-version { font-size: 12px; color: var(--p-text-muted); padding: 2px 2px 4px; }

/* 折叠态：只保留图标，与小皮顶栏折叠按钮联动 */
.sidemenu.collapsed { width: 64px; flex-basis: 64px; padding: 24px 8px 16px; }
.sidemenu.collapsed .brand-logo { height: 82px; flex-basis: 82px; padding: 0 0 18px; }
.sidemenu.collapsed .logo-mark { width: 44px; height: 44px; flex-basis: 44px; }
.sidemenu.collapsed .menu-title,
.sidemenu.collapsed .footer-version,
.sidemenu.collapsed .footer-logout span,
.sidemenu.collapsed .menu-item.active::after { display: none; }
.sidemenu.collapsed .menu-item { justify-content: center; padding: 0; }
.sidemenu.collapsed .menu-inner { flex: 0 0 auto; margin: 0; justify-content: center; }
.sidemenu.collapsed .footer-logout { justify-content: center; }
</style>
