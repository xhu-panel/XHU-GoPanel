import { request } from './client'

export const fetchCronJobs = () => request('GET', '/cron')
export const fetchCronSummary = () => request('GET', '/cron/summary')
export const fetchCronTemplates = () => request('GET', '/cron/templates')
export const createCronJob = (payload) => request('POST', '/cron', payload)
export const updateCronJob = (id, payload) => request('PUT', `/cron/${id}`, payload)
export const deleteCronJob = (id) => request('DELETE', `/cron/${id}`)
export const toggleCronJob = (id, enabled) => request('POST', `/cron/${id}/toggle`, { enabled })
export const runCronJob = (id) => request('POST', `/cron/${id}/run`)
export const fetchCronLogs = (id) => request('GET', `/cron/${id}/logs`)
export const clearCronLogs = (id) => request('DELETE', `/cron/${id}/logs`)
