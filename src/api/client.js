/**
 * 统一请求层：默认走 mock，VITE_USE_MOCK=false 时切换到真实 /api 后端
 * 鉴权：localStorage.Authorization（与面板安全入口 token 模型一致）
 */
export const USE_MOCK = import.meta.env.VITE_USE_MOCK !== 'false'

/**
 * 安全入口前缀：安装时随机生成 8 位字母数字入口，Nginx 仅放行 /<entry>/。
 * 前端在运行时从 location.pathname 识别，因此同一份 dist.tar.gz 可适配任意入口。
 * 无入口（本地开发 / 直连后端）时返回空串。
 */
export function panelEntryPrefix() {
  const m = location.pathname.match(/^\/([A-Za-z0-9]{8})(?:\/|$)/)
  return m ? `/${m[1]}` : ''
}

/** 统一生成带安全入口前缀的 API 路径 / WebSocket 路径 */
export function apiUrl(path) {
  const p = path.startsWith('/') ? path : `/${path}`
  return `${panelEntryPrefix()}/api${p}`
}

export function getToken() {
  return localStorage.getItem('Authorization') || ''
}

export function setToken(token) {
  if (token) localStorage.setItem('Authorization', token)
  else localStorage.removeItem('Authorization')
}

function handleUnauthorized() {
  setToken('')
  if (location.hash !== '#/login') location.hash = '#/login'
}

export async function request(method, path, data, extraHeaders) {
  if (!USE_MOCK) {
    let url = apiUrl(path)
    let body
    if (data !== undefined && data !== null) {
      if (method === 'GET' || method === 'HEAD') {
        const params = new URLSearchParams()
        Object.entries(data).forEach(([k, v]) => {
          if (v !== undefined && v !== null && v !== '') params.set(k, String(v))
        })
        const qs = params.toString()
        if (qs) url += (url.includes('?') ? '&' : '?') + qs
      } else {
        body = JSON.stringify(data)
      }
    }
    const res = await fetch(url, {
      method,
      credentials: 'same-origin',
      headers: {
        'Content-Type': 'application/json',
        Authorization: getToken(),
        ...(extraHeaders || {})
      },
      body
    })
    let json
    try {
      json = await res.json()
    } catch (e) {
      throw new Error(`服务响应异常 (${res.status})`)
    }
    if (res.status === 401 || json.code === 401) {
      if (path !== '/login') handleUnauthorized()
      throw new Error(json.msg || '未登录或会话已失效')
    }
    if (json.code !== 0) throw new Error(json.msg || '请求失败')
    return json.data
  }
  throw new Error(`Mock 路由未实现：${method} ${path}`)
}

/** 模拟网络延迟，便于观察 loading 态 */
export function delay(ms = 180) {
  return new Promise((resolve) => setTimeout(resolve, ms))
}
