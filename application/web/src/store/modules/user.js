import { defineStore } from 'pinia'
import { login, logout, getInfo, register } from '@/api/user'
import { getToken, setToken, removeToken } from '@/utils/auth'

export const useUserStore = defineStore('user', {
  state: () => ({ token: getToken() || '', name: '', avatar: '', userType: '', walletPassword: '' }),
  actions: {
    async login({ username, password }) {
      const data = new FormData()
      data.append('username', username.trim())
      data.append('password', password)
      const response = await login(data)
      this.$reset()
      this.token = response.jwt
      this.walletPassword = password
      setToken(response.jwt)
    },
    register({ username, password, userType }) {
      const data = new FormData()
      data.append('username', username.trim())
      data.append('password', password)
      data.append('userType', userType)
      return register(data)
    },
    async getInfo() {
      const response = await getInfo(this.token)
      if (!response.username) throw new Error('Verification failed, please Login again.')
      this.name = response.username
      this.userType = response.userType
      return response
    },
    async logout() {
      await logout()
      this.resetToken()
    },
    resetToken() {
      removeToken()
      this.$reset()
      this.token = ''
    }
  }
})
