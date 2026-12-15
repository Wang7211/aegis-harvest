// Existing image URLs concatenate a filename to this trailing slash.
export const apiBase = (import.meta.env.VITE_BASE_API || '').replace(/\/+$/, '') + '/'
export const frontendBase = import.meta.env.VITE_FRONTEND_URL || window.location.origin
