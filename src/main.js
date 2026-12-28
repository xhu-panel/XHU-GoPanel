import { createApp } from 'vue'
import Antd from 'ant-design-vue'
import 'ant-design-vue/dist/reset.css'
import './styles/tokens.css'
import App from './App.vue'
import router from './router'
import { installGlobalModalDrag } from './utils/modalDrag'

installGlobalModalDrag()
createApp(App).use(Antd).use(router).mount('#app')
