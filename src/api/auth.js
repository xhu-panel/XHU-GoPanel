import { request } from './client'

export function login(username, password) {
  return request('POST', '/login', { username, password })
}

export function logout() {
  return request('POST', '/logout')
}

export function authStatus() {
  return request('GET', '/auth/status')
}
