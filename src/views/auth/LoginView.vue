<script setup>
import { ref, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { login } from '../../api/auth'
import { setToken } from '../../api/client'
import { markAuthChanged } from '../../router'
import { useAppStore } from '../../store/app'

const { state, toggleDark } = useAppStore()
const route = useRoute()
const router = useRouter()

const remember = ref(localStorage.getItem('panel-remember') !== '0')
const savedUser = localStorage.getItem('panel-login-user')
if (savedUser === 'admin') {
  // 旧版本预填的 admin 不是真实账号，清除残留
  localStorage.removeItem('panel-login-user')
}
const username = ref(remember.value && savedUser && savedUser !== 'admin' ? savedUser : '')
const password = ref('')
const showPass = ref(false)
const submitting = ref(false)
const errorMsg = ref('')
const forgotHint = ref('')
const usernameInput = ref()
const passwordInput = ref()
const cardEl = ref()
let hintTimer = null

function onCardMove(e) {
  const el = cardEl.value
  if (!el) return
  const r = el.getBoundingClientRect()
  el.style.setProperty('--mx', (e.clientX - r.left) + 'px')
  el.style.setProperty('--my', (e.clientY - r.top) + 'px')
}

function onForgot() {
  forgotHint.value = '请联系管理员在「设置 → 管理员账号」修改密码'
  clearTimeout(hintTimer)
  hintTimer = setTimeout(() => { forgotHint.value = '' }, 4000)
}

async function onSubmit() {
  if (!username.value.trim() || !password.value) {
    errorMsg.value = '请输入账号和密码'
    return
  }
  submitting.value = true
  errorMsg.value = ''
  forgotHint.value = ''
  try {
    const name = username.value.trim()
    const data = await login(name, password.value)
    setToken(data.token)
    localStorage.setItem('panel-remember', remember.value ? '1' : '0')
    if (remember.value) localStorage.setItem('panel-login-user', name)
    else localStorage.removeItem('panel-login-user')
    markAuthChanged()
    const redirect = typeof route.query.redirect === 'string' && route.query.redirect.startsWith('/server/')
      ? route.query.redirect
      : '/server/overview'
    router.replace(redirect)
  } catch (e) {
    errorMsg.value = e.message || '登录失败，请重试'
  } finally {
    submitting.value = false
  }
}

onMounted(() => {
  setTimeout(() => (username.value ? passwordInput.value : usernameInput.value)?.focus(), 120)
  const preload = new Image()
  preload.src = state.dark ? './login-hero-3d-light.webp' : './login-hero-3d.webp'
})
</script>

<template>
  <div class="login-page" :class="{ light: !state.dark }">
    <header class="topbar">
      <div class="brand">
        <div class="logo" aria-hidden="true">
          <svg viewBox="0 0 64 64">
            <path d="M17 17 L26 17 L43 47 L34 47 Z" fill="#fff" />
            <path d="M47 17 L38 17 L21 47 L30 47 Z" fill="#c6dcff" />
            <circle cx="32" cy="32" r="3.2" fill="#4f8eff" />
          </svg>
        </div>
        <div class="brand-text">
          <span class="brand-name">熙弧面板</span>
          <span class="brand-en">XHU-GoPanel</span>
        </div>
      </div>

      <div class="hero-title">
        <h1>
          <span class="hero-main">一处入口，掌控全局</span>
          <span class="hero-desc">网站 · 数据库 · 防火墙 · 容器 · 安全</span>
        </h1>
      </div>

      <div class="top-actions">
        <div class="chips">
          <span class="chip"><i class="dot dot-blue"></i>nftables 防护</span>
          <span class="chip"><i class="dot dot-indigo"></i>Docker 容器</span>
          <span class="chip"><i class="dot dot-cyan"></i>Web 终端</span>
        </div>
        <button class="theme-btn" type="button" :title="state.dark ? '切换浅色主题' : '切换深色主题'" @click="toggleDark">
          <svg v-if="state.dark" viewBox="0 0 24 24" aria-hidden="true">
            <circle cx="12" cy="12" r="4" />
            <path d="M12 2v2.4M12 19.6V22M2 12h2.4M19.6 12H22M4.9 4.9l1.7 1.7M17.4 17.4l1.7 1.7M19.1 4.9l-1.7 1.7M6.6 17.4l-1.7 1.7" />
          </svg>
          <svg v-else viewBox="0 0 24 24" aria-hidden="true">
            <path d="M20.5 14.5A8.5 8.5 0 0 1 9.5 3.5a8.5 8.5 0 1 0 11 11Z" />
          </svg>
          <span>{{ state.dark ? '浅色' : '深色' }}</span>
        </button>
      </div>
    </header>

    <main class="stage">
      <section class="visual">
        <img
          class="hero"
          :src="state.dark ? './login-hero-3d.webp' : './login-hero-3d-light.webp'"
          alt="3D 服务器控制台"
          loading="eager"
          fetchpriority="high"
        />
      </section>

      <section class="auth">
        <div ref="cardEl" class="card" @mousemove="onCardMove">
          <div class="kicker">SECURE SIGN IN</div>
          <h2>欢迎回来</h2>
          <p class="desc">请输入管理员凭据以继续访问控制台</p>
          <form @submit.prevent="onSubmit" autocomplete="off">
            <div class="field">
              <label>账号</label>
              <div class="inp">
                <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="8" r="4" /><path d="M4 21c0-4 4-6 8-6s8 2 8 6" /></svg>
                <input ref="usernameInput" v-model="username" autocomplete="username" placeholder="请输入账号" />
              </div>
            </div>
            <div class="field">
              <label>密码</label>
              <div class="inp">
                <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="4" y="10" width="16" height="11" rx="2" /><path d="M8 10V7a4 4 0 0 1 8 0v3" /></svg>
                <input
                  ref="passwordInput"
                  v-model="password"
                  :type="showPass ? 'text' : 'password'"
                  autocomplete="current-password"
                  placeholder="请输入密码"
                />
                <button class="eye" type="button" @click="showPass = !showPass">{{ showPass ? '隐藏' : '显示' }}</button>
              </div>
            </div>
            <div v-if="errorMsg" class="err show">{{ errorMsg }}</div>
            <div v-if="forgotHint" class="hint">{{ forgotHint }}</div>
            <div class="row">
              <label title="保持 24 小时登录会话并记住账号，不保存密码">
                <input v-model="remember" type="checkbox" /> 自动登录
              </label>
              <a href="javascript:void(0)" @click="onForgot">忘记密码 ?</a>
            </div>
            <button class="submit" type="submit" :disabled="submitting">
              {{ submitting ? '验证中' : '登 录' }} <span class="arrow">→</span>
            </button>
          </form>
          <div class="foot"><span>PBKDF2-SHA256</span><span>SESSION 24H</span></div>
        </div>
      </section>
    </main>
  </div>
</template>

<style scoped>
.login-page {
  --bg: #0a1020;
  --stage-fade: #0a1020;
  --text: #eef3ff;
  --muted: #8b9bbd;
  --line: rgba(148, 175, 240, .14);
  --grid: rgba(148, 175, 240, .045);
  --blue: #3b82f6;
  --indigo: #6366f1;
  --cyan: #38bdf8;
  --accent: #38bdf8;
  --head-title: linear-gradient(120deg, #ffffff 10%, #b9d3ff 90%);
  --chip-color: #c7d9ff;
  --chip-bg: rgba(255, 255, 255, .04);
  --chip-border: rgba(148, 175, 240, .24);
  --card-bg: linear-gradient(158deg, rgba(30, 41, 68, .78), rgba(16, 23, 40, .88));
  --card-border: rgba(160, 190, 255, .16);
  --card-shadow: 0 32px 80px rgba(0, 0, 0, .5), inset 0 1px 0 rgba(255, 255, 255, .09);
  --card-glow: rgba(99, 145, 255, .16);
  --inp-bg: rgba(10, 16, 32, .55);
  --inp-border: rgba(148, 175, 240, .18);
  --label: #b7c6e6;
  --placeholder: #5e7096;
  --icon: #7f92bb;
  --foot: #6e80a4;
  --err: #ff8b8b;
  --link: #8ab4ff;
  --link-hover: #b6d2ff;
  --action-bg: rgba(255, 255, 255, .04);
  --action-border: rgba(148, 175, 240, .16);
  height: 100%;
  display: flex;
  flex-direction: column;
  position: relative;
  isolation: isolate;
  color: var(--text);
  font-family: "Inter", "PingFang SC", "Microsoft YaHei", system-ui, sans-serif;
  -webkit-font-smoothing: antialiased;
  overflow: hidden;
  background:
    radial-gradient(ellipse 60% 65% at 28% 48%, rgba(59, 130, 246, .16), transparent 68%),
    radial-gradient(ellipse 50% 60% at 92% 10%, rgba(99, 102, 241, .13), transparent 65%),
    linear-gradient(155deg, #0c1428 0%, #0a1020 55%, #080d19 100%);
  transition: background .28s ease, color .28s ease;
}
.login-page.light {
  --bg: #f4f7fc;
  --stage-fade: #eef4fd;
  --text: #16223c;
  --muted: #647496;
  --line: rgba(30, 58, 110, .12);
  --grid: rgba(40, 80, 150, .055);
  --accent: #2563eb;
  --head-title: linear-gradient(120deg, #122242 10%, #3563b8 90%);
  --chip-color: #2d4a7d;
  --chip-bg: rgba(59, 130, 246, .08);
  --chip-border: rgba(59, 130, 246, .2);
  --card-bg: linear-gradient(158deg, rgba(255, 255, 255, .94), rgba(238, 245, 255, .9));
  --card-border: rgba(60, 100, 180, .16);
  --card-shadow: 0 26px 64px rgba(30, 58, 110, .13), inset 0 1px 0 rgba(255, 255, 255, .9);
  --card-glow: rgba(59, 130, 246, .09);
  --inp-bg: rgba(244, 248, 255, .9);
  --inp-border: rgba(60, 100, 180, .2);
  --label: #344a72;
  --placeholder: #93a4c4;
  --icon: #7c8fb4;
  --foot: #8898b6;
  --err: #d93f4b;
  --link: #2f6fe8;
  --link-hover: #184fb8;
  --action-bg: rgba(30, 58, 110, .045);
  --action-border: rgba(30, 58, 110, .13);
  background:
    radial-gradient(ellipse 60% 65% at 28% 48%, rgba(96, 165, 250, .18), transparent 68%),
    radial-gradient(ellipse 50% 60% at 92% 10%, rgba(129, 140, 248, .14), transparent 65%),
    linear-gradient(155deg, #f7faff 0%, #eef4fd 55%, #e9f0fb 100%);
}
.login-page::before {
  content: '';
  position: absolute;
  inset: 0;
  z-index: -1;
  pointer-events: none;
  background-image:
    linear-gradient(to right, var(--grid) 1px, transparent 1px),
    linear-gradient(to bottom, var(--grid) 1px, transparent 1px);
  background-size: 56px 56px;
  -webkit-mask-image: radial-gradient(ellipse 80% 80% at 40% 50%, #000 10%, transparent 100%);
  mask-image: radial-gradient(ellipse 80% 80% at 40% 50%, #000 10%, transparent 100%);
}

.topbar {
  min-height: 92px;
  flex: none;
  display: grid;
  grid-template-columns: 1fr auto 1fr;
  align-items: center;
  gap: 24px;
  padding: 12px clamp(26px, 3.6vw, 56px);
  border-bottom: 1px solid var(--line);
  position: relative;
  z-index: 5;
}
.brand { display: flex; align-items: center; gap: 14px; justify-self: start; }
.logo {
  width: 48px;
  height: 48px;
  border-radius: 13px;
  display: grid;
  place-items: center;
  background: linear-gradient(135deg, #4f8eff, #6366f1);
  box-shadow: 0 6px 24px rgba(79, 142, 255, .48), inset 0 1px 0 rgba(255, 255, 255, .28);
}
.logo svg { width: 36px; height: 36px; }
.brand-text { display: flex; flex-direction: column; gap: 2px; }
.brand-name { font-size: 19px; font-weight: 650; letter-spacing: .06em; color: var(--text); white-space: nowrap; line-height: 1.2; }
.brand-en {
  font-size: 15px;
  font-weight: 700;
  letter-spacing: .14em;
  line-height: 1.2;
  background: var(--head-title);
  -webkit-background-clip: text;
  background-clip: text;
  color: transparent;
  white-space: nowrap;
}

.hero-title {
  justify-self: center;
  text-align: center;
  white-space: nowrap;
}
.hero-title h1 {
  margin: 0;
  display: flex;
  align-items: baseline;
  justify-content: center;
  gap: 16px;
}
.hero-main {
  font-size: clamp(22px, 2vw, 27px);
  font-weight: 600;
  letter-spacing: .05em;
  line-height: 1.3;
  background: var(--head-title);
  -webkit-background-clip: text;
  background-clip: text;
  color: transparent;
}
.hero-desc {
  font-size: 12px;
  font-weight: 400;
  letter-spacing: .1em;
  color: var(--muted);
}

.top-actions { display: flex; align-items: center; gap: 12px; justify-self: end; }
.chips { display: flex; flex-wrap: nowrap; justify-content: flex-end; gap: 6px; }
.chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 10px;
  letter-spacing: .04em;
  color: var(--chip-color);
  padding: 5px 9px;
  border: 1px solid var(--chip-border);
  border-radius: 99px;
  background: var(--chip-bg);
  backdrop-filter: blur(8px);
  white-space: nowrap;
}
.dot { width: 6px; height: 6px; border-radius: 50%; flex: none; }
.dot-blue { background: #4f8eff; box-shadow: 0 0 8px rgba(79, 142, 255, .7); }
.dot-indigo { background: #818cf8; box-shadow: 0 0 8px rgba(129, 140, 248, .7); }
.dot-cyan { background: #38bdf8; box-shadow: 0 0 8px rgba(56, 189, 248, .7); }
.theme-btn {
  height: 32px;
  padding: 0 11px;
  border-radius: 8px;
  border: 1px solid var(--action-border);
  background: var(--action-bg);
  color: var(--muted);
  font-family: inherit;
  font-size: 11px;
  letter-spacing: .06em;
  display: flex;
  align-items: center;
  gap: 7px;
  cursor: pointer;
  transition: border-color .2s, color .2s, background .2s;
}
.theme-btn:hover { color: var(--text); border-color: var(--blue); }
.theme-btn svg { width: 15px; height: 15px; fill: none; stroke: currentColor; stroke-width: 1.7; stroke-linecap: round; stroke-linejoin: round; }

.stage {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: 58% 42%;
  position: relative;
  z-index: 2;
}
.visual { position: relative; overflow: hidden; display: flex; align-items: center; justify-content: center; }
.visual::after {
  content: '';
  position: absolute;
  inset: 0;
  pointer-events: none;
  background: linear-gradient(90deg, transparent 72%, var(--stage-fade) 100%),
              linear-gradient(0deg, var(--stage-fade) 0%, transparent 18%);
}
.login-page.light .visual::after { display: none; }
.hero {
  width: min(820px, 94%);
  position: relative;
  z-index: 1;
  animation: float 9s ease-in-out infinite alternate;
  filter: drop-shadow(0 30px 60px rgba(0, 0, 0, .45));
}
.login-page.light .hero { filter: drop-shadow(0 24px 44px rgba(40, 70, 130, .14)); }
@keyframes float {
  from { transform: translateY(0) scale(1); }
  to { transform: translateY(-12px) scale(1.012); }
}

.auth { display: grid; place-items: center; padding: 22px clamp(24px, 3vw, 48px); }
.card {
  position: relative;
  width: 100%;
  max-width: 392px;
  padding: 38px 38px 30px;
  border-radius: 18px;
  overflow: hidden;
  background: var(--card-bg);
  border: 1px solid var(--card-border);
  backdrop-filter: blur(22px);
  -webkit-backdrop-filter: blur(22px);
  box-shadow: var(--card-shadow);
  animation: rise .55s cubic-bezier(.2, .8, .2, 1) both;
}
@keyframes rise { from { opacity: 0; transform: translateY(16px); } to { opacity: 1; transform: none; } }
.card::before {
  content: '';
  position: absolute;
  top: 0;
  left: 28px;
  right: 28px;
  height: 1px;
  background: linear-gradient(90deg, transparent, rgba(125, 175, 255, .8), transparent);
}
.card::after {
  content: '';
  position: absolute;
  inset: 0;
  pointer-events: none;
  opacity: .55;
  background: radial-gradient(360px circle at var(--mx, 50%) var(--my, 0%), var(--card-glow), transparent 55%);
}
.card > * { position: relative; z-index: 1; }
.kicker { font-size: 10px; letter-spacing: .24em; color: var(--accent); margin-bottom: 10px; }
.card h2 { margin: 0 0 7px; font-size: 25px; font-weight: 600; letter-spacing: .04em; color: var(--text); }
.card .desc { margin: 0 0 28px; font-size: 12px; color: var(--muted); letter-spacing: .04em; }

.field { margin-bottom: 16px; }
.field label { display: block; font-size: 11px; color: var(--label); letter-spacing: .08em; margin-bottom: 8px; }
.inp {
  height: 46px;
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 0 14px;
  border-radius: 10px;
  background: var(--inp-bg);
  border: 1px solid var(--inp-border);
  transition: border-color .2s, box-shadow .2s;
}
.inp:focus-within {
  border-color: var(--blue);
  box-shadow: 0 0 0 3px rgba(59, 130, 246, .16), inset 0 0 18px rgba(59, 130, 246, .06);
}
.inp svg { width: 16px; height: 16px; fill: none; stroke: var(--icon); stroke-width: 1.7; flex: none; }
.inp input {
  flex: 1;
  min-width: 0;
  border: 0;
  outline: 0;
  background: transparent;
  color: var(--text);
  font-size: 14px;
  font-family: inherit;
  letter-spacing: .02em;
}
.inp input::placeholder { color: var(--placeholder); }
.eye { border: 0; background: none; color: var(--icon); cursor: pointer; font-size: 11px; }
.eye:hover { color: var(--accent); }
.err { margin: -4px 0 12px; font-size: 12px; color: var(--err); }
.hint { margin: -4px 0 12px; font-size: 11px; color: var(--link); }
.row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin: 6px 0 22px;
  font-size: 12px;
  color: var(--muted);
}
.row label { display: flex; align-items: center; gap: 7px; cursor: pointer; }
.row input { accent-color: var(--blue); }
.row a { color: var(--link); text-decoration: none; }
.row a:hover { color: var(--link-hover); }
.submit {
  width: 100%;
  height: 48px;
  border: 0;
  border-radius: 10px;
  cursor: pointer;
  background: linear-gradient(135deg, #3b82f6, #6366f1);
  color: #fff;
  font-family: inherit;
  font-size: 15px;
  font-weight: 600;
  letter-spacing: .18em;
  box-shadow: 0 12px 28px rgba(59, 130, 246, .35);
  transition: transform .18s, box-shadow .18s, filter .18s;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 12px;
}
.submit:hover:not(:disabled) { filter: brightness(1.1); transform: translateY(-1px); box-shadow: 0 16px 36px rgba(99, 102, 241, .46); }
.submit:disabled { opacity: .75; cursor: wait; }
.submit .arrow { font-size: 17px; font-weight: 400; transition: transform .2s; }
.submit:hover .arrow { transform: translateX(4px); }
.foot {
  margin-top: 24px;
  padding-top: 16px;
  border-top: 1px solid var(--line);
  display: flex;
  justify-content: space-between;
  font-size: 10px;
  letter-spacing: .08em;
  color: var(--foot);
}

@media (max-width: 1320px) {
  .topbar { gap: 16px; }
  .hero-desc { font-size: 11px; letter-spacing: .08em; }
}
@media (max-width: 1120px) {
  .topbar { display: flex; flex-wrap: wrap; justify-content: space-between; min-height: 0; }
  .brand { order: 1; }
  .top-actions { order: 2; }
  .hero-title { order: 3; flex: 1 1 100%; border-top: 1px solid var(--line); padding: 10px 0 2px; white-space: normal; }
  .hero-title h1 { flex-wrap: wrap; }
}
@media (max-width: 960px) {
  .stage { grid-template-columns: 1fr; }
  .visual { display: none; }
}
@media (max-width: 720px) {
  .chips { flex-wrap: wrap; justify-content: flex-start; }
}
@media (prefers-reduced-motion: reduce) {
  .hero, .card { animation: none; }
  .submit, .inp { transition: none; }
}
</style>
