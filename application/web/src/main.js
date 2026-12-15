import { createApp } from 'vue'
import ElementPlus from 'element-plus'
import locale from 'element-plus/es/locale/lang/zh-cn'
import 'normalize.css/normalize.css'
import 'element-plus/dist/index.css'
import 'element-plus/theme-chalk/display.css'
import '@/styles/index.scss'
import '@/styles/flow.scss'
import App from './App.vue'
import pinia from './store'
import router from './router'
import SvgIcon from '@/components/SvgIcon/index.vue'
import { icons } from '@/icons'
import '@/permission'

const app = createApp(App)
app.use(pinia)
app.use(router)
app.use(ElementPlus, { locale })
app.component('SvgIcon', SvgIcon)
for (const [name, icon] of Object.entries(icons)) {
  app.component(name, icon)
}
app.mount('#app')
