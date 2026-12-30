import { request } from './client'

export const fetchFirewallStatus = () => request('GET', '/firewall/status')
export const fetchFirewallRules = () => request('GET', '/firewall/rules')
export const fetchFirewallPreview = (policy) => request('GET', '/firewall/preview', { policy })
export const fetchFirewallSnapshots = () => request('GET', '/firewall/snapshots')

export const createFirewallRule = (payload) => request('POST', '/firewall/rules', payload)
export const updateFirewallRule = (id, payload) => request('PUT', `/firewall/rules/${id}`, payload)
export const deleteFirewallRule = (id) => request('DELETE', `/firewall/rules/${id}`)
export const applyFirewall = (policy) => request('POST', '/firewall/apply', { policy })
export const rollbackFirewall = (snapshot) => request('POST', '/firewall/rollback', { snapshot })
export const blockFirewallIP = (payload) => request('POST', '/firewall/block-ip', payload)
