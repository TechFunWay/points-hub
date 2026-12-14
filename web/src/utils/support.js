// 支持作者提示状态：只有「已支持」永久抑制；暂不支持/关闭只抑制当前版本。
// 键统一带 pointshub. 前缀，避免同源下与其他应用互相干扰。
const KEY_SUPPORTED = 'pointshub.donate_supported';
const KEY_SUPPORTED_VERSION = 'pointshub.donate_supported_version';
const KEY_AUTO_PROMPT_VERSION = 'pointshub.donate_auto_prompt_version';
const KEY_BANNER_DISMISSED_VERSION = 'pointshub.donate_banner_dismissed_version';

function read(key) {
  try {
    return localStorage.getItem(key) || '';
  } catch (e) {
    return '';
  }
}

function write(key, value) {
  try {
    localStorage.setItem(key, value);
  } catch (e) {
    /* 隐私模式下不可用，忽略 */
  }
}

export function getSupportedVersion() {
  return read(KEY_SUPPORTED_VERSION);
}

export function getBannerDismissedVersion() {
  return read(KEY_BANNER_DISMISSED_VERSION);
}

export function hasSupported() {
  return read(KEY_SUPPORTED) === '1' || !!read(KEY_SUPPORTED_VERSION);
}

export function markSupported(version) {
  write(KEY_SUPPORTED, '1');
  if (version) write(KEY_SUPPORTED_VERSION, version);
}

export function markVersionPrompted(version) {
  if (version) write(KEY_AUTO_PROMPT_VERSION, version);
}

export function markBannerDismissed(version) {
  if (version) write(KEY_BANNER_DISMISSED_VERSION, version);
}

export function shouldAutoPrompt(version) {
  if (!version) return false;
  if (hasSupported()) return false;
  if (getSupportedVersion() === version) return false;
  return read(KEY_AUTO_PROMPT_VERSION) !== version;
}

export function shouldShowBanner(version, supportedVersion, bannerDismissedVersion) {
  if (!version) return false;
  return supportedVersion !== version && bannerDismissedVersion !== version;
}
