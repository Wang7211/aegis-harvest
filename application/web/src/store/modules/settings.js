import { defineStore } from 'pinia'
import defaults from '@/settings'

export const useSettingsStore = defineStore('settings', {
  state: () => ({ ...defaults }),
  actions: {
    changeSetting({ key, value }) {
      if (Object.hasOwn(this.$state, key)) this[key] = value
    }
  }
})
