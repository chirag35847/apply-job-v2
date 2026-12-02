const API_URL = import.meta.env.VITE_API_URL || 'http://localhost:8080'

async function request(path, opts = {}) {
  const res = await fetch(`${API_URL}${path}`, {
    headers: { 'Content-Type': 'application/json' },
    ...opts,
  })
  if (!res.ok) {
    const body = await res.json().catch(() => ({}))
    throw new Error(body.error || `request failed: ${res.status}`)
  }
  if (res.status === 204) return null
  return res.json()
}

export const api = {
  health: () => request('/api/health'),

  startLogin: () => request('/api/login/start', { method: 'POST' }),
  loginStatus: () => request('/api/login/status'),
  logout: () => request('/api/login/logout', { method: 'POST' }),

  fetchJobs: () => request('/api/jobs/fetch', { method: 'POST' }),
  listJobs: (filters) => {
    const params = new URLSearchParams()
    Object.entries(filters || {}).forEach(([k, v]) => {
      if (v !== undefined && v !== null && v !== '') params.set(k, v)
    })
    return request(`/api/jobs?${params.toString()}`)
  },

  listFavorites: () => request('/api/favorites'),
  addFavorite: (company) =>
    request('/api/favorites', { method: 'POST', body: JSON.stringify({ company }) }),
  removeFavorite: (company) =>
    request(`/api/favorites/${encodeURIComponent(company)}`, { method: 'DELETE' }),

  applyStart: (jobId) =>
    request('/api/apply/start', { method: 'POST', body: JSON.stringify({ jobId }) }),
  applyAnswer: (key, label, value, save) =>
    request('/api/apply/answer', { method: 'POST', body: JSON.stringify({ key, label, value, save }) }),
  applyCancel: () => request('/api/apply/cancel', { method: 'POST' }),

  listAnswers: () => request('/api/answers'),
  upsertAnswer: (questionLabel, fieldType, answerValue) =>
    request('/api/answers', {
      method: 'POST',
      body: JSON.stringify({ questionLabel, fieldType, answerValue }),
    }),
  deleteAnswer: (id) => request(`/api/answers/${id}`, { method: 'DELETE' }),

  getResume: () => request('/api/resume'),
  saveResume: (content) =>
    request('/api/resume', { method: 'POST', body: JSON.stringify({ content }) }),
  compileResume: (content) =>
    request('/api/resume/compile', { method: 'POST', body: JSON.stringify({ content }) }),

  tailorStart: (jobId) =>
    request('/api/apply/tailor', { method: 'POST', body: JSON.stringify({ jobId }) }),
  tailorRetryLine: (jobId, line, instruction) =>
    request('/api/apply/tailor/retry-line', {
      method: 'POST',
      body: JSON.stringify({ jobId, line, instruction }),
    }),
  tailorApprove: (jobId) =>
    request('/api/apply/tailor/approve', { method: 'POST', body: JSON.stringify({ jobId }) }),
  tailorSkip: () => request('/api/apply/tailor/skip', { method: 'POST' }),
}
