import './theme.js';
import './style.css';
import './style-admin.css';
import './mobile-keyboard.css';
import { installMobileKeyboard } from './utils/mobile-keyboard.js';
import { createApp } from 'vue';
import App from './App.vue';
import { router } from './router.js';
import { loadTheme } from './theme.js';
// 手机端软键盘标准：固定页面壳，键盘只让当前滚动区为输入框让位，不重排整页。
installMobileKeyboard();

const app = createApp(App);
app.use(router);
app.mount('#app');
// 启动即向服务端解析外观：系统默认 + 当前登录账号的个人偏好（个人空字段继承系统）。
loadTheme();