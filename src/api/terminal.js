import { request } from './client'

export const fetchTerminalHosts = () => request('GET', '/terminal/hosts')
export const saveTerminalHost = (payload) => request('POST', '/terminal/hosts', payload)
export const deleteTerminalHost = (id) => request('DELETE', `/terminal/hosts/${id}`)
export const probeSSHHost = (host, port) => request('GET', '/terminal/ssh/probe', { host, port })
export const fetchTerminalRecordings = () => request('GET', '/terminal/recordings')
