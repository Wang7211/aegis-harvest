import { shallowMount } from '@vue/test-utils'
import SvgIcon from '@/components/SvgIcon/index.vue'
import userIcon from '@/icons/svg/user.svg?url'

describe('SvgIcon.vue', () => {
  it('loads a local SVG through Vite', () => {
    const wrapper = shallowMount(SvgIcon, { props: { iconClass: 'user' } })
    expect(wrapper.find('image').attributes('href')).toBe(userIcon)
  })
  it('reacts to className changes', async () => {
    const wrapper = shallowMount(SvgIcon, { props: { iconClass: 'user' } })
    await wrapper.setProps({ className: 'test' })
    expect(wrapper.classes()).toContain('test')
  })
  it('renders external icons as a mask', () => {
    const wrapper = shallowMount(SvgIcon, { props: { iconClass: 'https://example.com/icon.svg' } })
    expect(wrapper.find('.svg-external-icon').exists()).toBe(true)
  })
})
