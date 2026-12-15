import { createPinia, setActivePinia } from 'pinia'
import { useUserStore } from '@/store/modules/user'
import { login, getInfo, logout } from '@/api/user'
import { getToken, removeToken } from '@/utils/auth'

vi.mock('@/api/user', () => ({
  login: vi.fn(), getInfo: vi.fn(), logout: vi.fn(), register: vi.fn()
}))

describe('Pinia user session', () => {
  beforeEach(() => {
    removeToken()
    setActivePinia(createPinia())
    vi.clearAllMocks()
  })
  afterEach(removeToken)

  it('preserves form login, role loading and logout', async () => {
    login.mockResolvedValue({ jwt: 'session-token' })
    getInfo.mockResolvedValue({ username: 'farmer', userType: '种植户' })
    logout.mockResolvedValue({ code: 200 })
    const user = useUserStore()
    await user.login({ username: ' farmer ', password: 'secret' })
    expect(login.mock.calls[0][0].get('username')).toBe('farmer')
    expect(getToken()).toBe('session-token')
    await user.getInfo()
    expect(user.name).toBe('farmer')
    expect(user.userType).toBe('种植户')
    await user.logout()
    expect(getToken()).toBeUndefined()
    expect(user.token).toBe('')
    expect(user.name).toBe('')
    expect(user.userType).toBe('')
  })

  it('clears the previous identity before loading a different account', async () => {
    const user = useUserStore()
    user.name = 'previous-user'
    user.userType = '种植户'
    login.mockResolvedValue({ jwt: 'consumer-session' })
    await user.login({ username: 'consumer', password: 'secret' })
    expect(user.name).toBe('')
    expect(user.userType).toBe('')
    expect(user.token).toBe('consumer-session')
  })
})
