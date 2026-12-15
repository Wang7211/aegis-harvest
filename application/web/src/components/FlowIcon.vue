<template>
  <svg
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="1.7"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <path v-for="(d, i) in paths[name] || paths.Grid" :key="i" :d="d" />
  </svg>
</template>
<script setup>
defineProps({ name: { type: String, default: 'Grid' } })
const paths = {
  Grid: ['M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z'],
  Sprout: ['M12 21V11 M12 15C3 16 3 6 3 6s9-1 9 9Z M12 11c0-8 9-8 9-8s1 9-9 8Z'],
  ShieldCheck: ['M12 3l8 3v6c0 5-8 9-8 9s-8-4-8-9V6z M8 12l3 3 5-6'],
  Factory: ['M3 21V10l6 3V8l6 3V3h4l2 18z M7 17h1 M12 17h1 M17 17h1'],
  Truck: ['M3 5h12v13H3z M15 9h4l3 5v4h-7 M7 18a2 2 0 1 0 .01 0 M18 18a2 2 0 1 0 .01 0'],
  Store: [
    'M3 9l2-6h14l2 6 M3 9v3c0 2 4 2 4 0 0 2 5 2 5 0 0 2 5 2 5 0 0 2 4 2 4 0V9z M5 14v7h14v-7 M9 21v-6h6v6'
  ],
  File: ['M6 3h8l4 4v14H6z M14 3v5h4 M9 12h6 M9 16h6'],
  Users: [
    'M16 21v-3a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v3 M9 3a4 4 0 1 0 .01 0 M17 4a4 4 0 0 1 0 8 M22 21v-3a4 4 0 0 0-3-4'
  ],
  Alert: ['M12 3L2 21h20z M12 9v5 M12 18h.01'],
  Key: ['M14 7a5 5 0 1 0 3 9L21 12l-3-3-4 4 M6 9h.01'],
  Search: ['M10 3a7 7 0 1 0 .01 0 M15 15l6 6'],
  Activity: ['M2 12h5l3-8 4 16 3-8h5'],
  Layers: ['M12 3L2 8l10 5 10-5z M2 13l10 5 10-5 M2 18l10 5 10-5'],
  Chevron: ['M9 5l7 7-7 7'],
  Check: ['M5 12l4 4L19 6'],
  Plus: ['M12 5v14 M5 12h14'],
  Refresh: ['M20 7v5h-5 M4 17v-5h5 M5 7a8 8 0 0 1 14-1 M19 17a8 8 0 0 1-14 1'],
  Logout: ['M10 4H4v16h6 M14 8l4 4-4 4 M8 12h12'],
  Menu: ['M4 6h16 M4 12h16 M4 18h16'],
  Copy: ['M9 9h12v12H9z M15 9V3H3v12h6'],
  Clock: ['M12 3a9 9 0 1 0 .01 0 M12 7v5l3 2'],
  Box: ['M12 3l9 5-9 5-9-5z M3 8v9l9 5 9-5V8 M12 13v9'],
  Link: [
    'M10 14l4-4 M8 16l-1 1a4 4 0 0 1-6-6l4-4a4 4 0 0 1 6 0 M16 8l1-1a4 4 0 0 1 6 6l-4 4a4 4 0 0 1-6 0'
  ]
}
</script>
