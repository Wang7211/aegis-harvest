import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { createRouter, createMemoryHistory } from 'vue-router'
import ElementPlus from 'element-plus'
import Breadcrumb from '@/components/Breadcrumb/index.vue'

const Page = { template: '<router-view />' }
const routes = [
  { path: '/uplink', name: 'Uplink', component: Page, meta: { title: '??????' } },
  {
    path: '/menu', component: Page, meta: { title: 'menu' },
    children: [{
      path: 'menu1', component: Page, meta: { title: 'menu1' },
      children: [
        { path: 'details', component: Page, meta: { title: 'details' } },
        { path: 'hidden', component: Page }
      ]
    }]
  }
]

describe('Breadcrumb.vue', () => {
  it.each([
    ['/uplink', 1],
    ['/menu/menu1', 3],
    ['/menu/menu1/details', 4],
    ['/menu/menu1/hidden', 3]
  ])('renders %s', async (path, expected) => {
    const router = createRouter({ history: createMemoryHistory(), routes })
    await router.push(path)
    await router.isReady()
    const wrapper = mount(Breadcrumb, { global: { plugins: [router, ElementPlus] } })
    await nextTick()
    const items = wrapper.findAll('.el-breadcrumb__inner')
    expect(items).toHaveLength(expected)
    expect(items.at(-1).find('a').exists()).toBe(false)
    wrapper.unmount()
  })
})
