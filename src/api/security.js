import { request } from './client'

export const fetchSecurityOverview = () => request('GET', '/security/overview')
export const fetchSSHConfig = () => request('GET', '/security/ssh-config')
export const updateSSHConfig = (payload) => request('PUT', '/security/ssh-config', payload)
export const fetchSSHPubkeys = () => request('GET', '/security/ssh-pubkeys')
export const addSSHPubkey = (pubkey) => request('POST', '/security/ssh-pubkey', { pubkey })
export const deleteSSHPubkey = (fingerprint) => request('DELETE', '/security/ssh-pubkey', { fingerprint })
export const hardenSSH = (payload) => request('POST', '/security/ssh-harden', payload)
export const rollbackSSH = (backup) => request('POST', '/security/ssh-rollback', { backup })
export const fetchLoginRecords = (params) => request('GET', '/security/login-records', params)
export const fetchFail2ban = () => request('GET', '/security/fail2ban')
export const blockSecurityIP = (payload) => request('POST', '/security/block-ip', payload)
