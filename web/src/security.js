// 登录安全开关：管理端登录、用户端登录、查询码页共用同一份公开配置。
// 「登录是否需要验证码」由系统配置控制，后端 verifyCaptcha 读同一份配置兜底：
// 前端只是不再画输入框，绕过前端提交空验证码也一律按后端配置判定，安全性不依赖这一层。
import { ref } from 'vue';
import { call } from './api.js';
import { applySiteName } from './site.js';
import { applySystemDefaults } from './theme.js';
import { applyPublicBaseUrl } from './appBase.js';

// captchaRequired 默认 true：读不到配置时按「需要验证码」处理，不会因为接口抖动放宽校验。
export const captchaRequired = ref(true);

let inflight = null;

export function applyLoginSecurity(d) {
  if (d && typeof d.login_captcha_required === 'boolean') captchaRequired.value = d.login_captcha_required;
  if (d && typeof d.site_name === 'string') applySiteName(d.site_name);
  // 公开配置同时带回外观系统默认值：登录页与未登录页面按系统默认渲染（个人偏好登录后再叠加）。
  if (d) applySystemDefaults(d);
  // 二维码 / 复制链接的基址：网关域下是应用原生 IP:端口，不是当前页面地址。
  if (d) applyPublicBaseUrl(d.public_base_url);
}

// loadLoginSecurity 读取公开配置并回填开关，返回整个配置对象供登录页复用（登录方式、术语等）。
// force=true 时重新拉取：每次进登录页都刷新一次，管理员刚改完开关退出登录就能立刻看到新形态。
// 失败返回 null 并保持上一次的开关值，登录页照常可用。
export function loadLoginSecurity(force = false) {
  if (force || !inflight) {
    inflight = call('/pointshub/public/template', { quiet: true })
      .then((d) => { applyLoginSecurity(d); return d || null; })
      .catch(() => null);
  }
  return inflight;
}

