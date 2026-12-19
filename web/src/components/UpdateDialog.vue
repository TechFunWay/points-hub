<template>
  <Teleport to="body">
    <div v-if="updateDialogVisible" class="upd-mask" @click.self="closeUpdateDialog">
      <div class="upd-sheet" role="dialog" aria-modal="true" aria-labelledby="upd-title">
        <div class="upd-head">
          <h3 id="upd-title">版本与更新</h3>
          <button class="upd-x" type="button" aria-label="关闭" @click="closeUpdateDialog">×</button>
        </div>

        <div class="upd-vers">
          <div><span>当前版本</span><b class="num">{{ currentVersion || '—' }}</b></div>
          <div><span>最新版本</span><b class="num">{{ updateChecking ? '检查中…' : (latestVersion || '—') }}</b></div>
        </div>

        <p v-if="updateError" class="upd-error">{{ updateError }}</p>
        <p v-if="updateInfo?.latest_error" class="upd-error">{{ updateInfo.latest_error }}</p>

        <template v-if="hasUpdate">
          <div class="upd-new">发现新版本 <b>{{ latestVersion }}</b>，建议升级以获得最新功能和修复。</div>
          <div v-if="updateInfo?.name" class="upd-name">{{ updateInfo.name }}</div>
          <div class="upd-notes-box">
            <div class="upd-label">更新日志</div>
            <div v-if="noteLines.length" class="upd-notes">
              <div v-for="(line, i) in noteLines" :key="i" :class="{ 'upd-nh': line.head, 'upd-nb': line.bullet }">{{ line.text }}</div>
            </div>
            <div v-else class="upd-muted">该版本没有填写更新日志</div>
          </div>
          <div class="upd-links">
            <a v-if="updateInfo?.download_url" :href="updateInfo.download_url" target="_blank" rel="noopener">前往发行版下载</a>
            <a v-if="updateInfo?.github_url" :href="updateInfo.github_url" target="_blank" rel="noopener">GitHub 发行版</a>
            <a v-if="updateInfo?.gitee_url" :href="updateInfo.gitee_url" target="_blank" rel="noopener">Gitee 发行版</a>
          </div>

          <template v-if="canApply">
            <button class="btn pri block" type="button" :disabled="updateApplying" @click="startUpdate">
              {{ updateApplying ? '更新中…' : '立即更新' }}
            </button>
            <p v-if="updateApplyMessage" class="upd-msg" :class="{ bad: updateApplyFailed, ok: !updateApplyFailed && updateApplyMessage.includes('已更新') }">{{ updateApplyMessage }}</p>
            <p class="upd-hint">点「立即更新」会下载对应安装包、校验后替换程序与前端并自动重启，数据目录不受影响。仅超级管理员可执行。</p>
          </template>
          <p v-else class="upd-onlysuper">更新只能由超级管理员执行；普通管理员可查看更新信息与下载链接。</p>
        </template>
        <div v-else-if="!updateChecking && updateInfo" class="upd-latest">已经是最新版本</div>
        <div v-else-if="!updateChecking && !updateInfo" class="upd-muted">还没有检查到更新信息。</div>

        <div class="upd-actions">
          <button class="btn gh" type="button" :disabled="updateChecking" @click="checkUpdateNow">{{ updateChecking ? '检查中…' : '重新检查' }}</button>
          <button class="btn pri" type="button" @click="closeUpdateDialog">关闭</button>
        </div>
        <p class="upd-foot">更新检查会访问 Gitee / GitHub 发行版；下载与安装不会影响现有数据。</p>
      </div>
    </div>
  </Teleport>
</template>

<script setup>
import { computed } from 'vue';
import {
  updateDialogVisible, updateInfo, updateChecking, updateError, hasUpdate,
  currentVersion, latestVersion, canApply, updateApplying, updateApplyMessage,
  updateApplyFailed, closeUpdateDialog, checkUpdateNow, startUpdate,
} from '../updates.js';

// 把更新日志的 Markdown 简化为文本行：标题加粗、列表加圆点，不拼 HTML，避免 XSS。
const noteLines = computed(() => {
  const raw = String(updateInfo.value?.notes || '').replace(/\r/g, '');
  return raw.split('\n').map((s) => s.trim()).filter(Boolean).map((s) => {
    const head = /^#{1,6}\s/.test(s);
    const bullet = /^[-*+]\s+/.test(s);
    const text = s.replace(/^#{1,6}\s+/, '').replace(/^[-*+]\s+/, '• ').slice(0, 400);
    return { head, bullet, text };
  });
});
</script>

<style scoped>
.upd-mask { position: fixed; inset: 0; z-index: 72; display: flex; align-items: center; justify-content: center; padding: 16px; background: rgba(15, 17, 21, .55); }
.upd-sheet { width: 100%; max-width: 500px; max-height: 92vh; max-height: 92dvh; overflow-y: auto; background: var(--card); color: var(--ink); border-radius: 18px; padding: 16px 18px 14px; box-shadow: 0 20px 60px rgba(0,0,0,.22); }
.upd-head { display: flex; align-items: center; justify-content: space-between; gap: 10px; }
.upd-head h3 { font-size: calc(17px * var(--font-scale, 1)); font-weight: 800; margin: 0; }
.upd-x { width: 30px; height: 30px; border: 0; background: transparent; color: var(--muted); font-size: 20px; line-height: 1; cursor: pointer; }
.upd-vers { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; margin: 10px 0 12px; }
.upd-vers > div { display: flex; align-items: center; justify-content: space-between; gap: 8px; padding: 9px 11px; border: 1px solid var(--line); border-radius: 11px; background: var(--card2); font-size: calc(11px * var(--font-scale, 1)); color: var(--muted); }
.upd-vers b { color: var(--ink); font-size: calc(13px * var(--font-scale, 1)); }
.upd-error { margin: 0 0 10px; font-size: calc(11.5px * var(--font-scale, 1)); line-height: 1.6; color: var(--bad); }
.upd-new { padding: 9px 11px; border: 1px solid color-mix(in srgb, var(--b500) 35%, var(--line)); border-radius: 11px; background: color-mix(in srgb, var(--b500) 8%, var(--card)); font-size: calc(12.5px * var(--font-scale, 1)); line-height: 1.6; }
.upd-name { margin-top: 8px; font-size: calc(11px * var(--font-scale, 1)); color: var(--muted); }
.upd-notes-box { margin-top: 10px; border: 1px solid var(--line); border-radius: 11px; padding: 10px 11px; }
.upd-label { font-size: calc(10.5px * var(--font-scale, 1)); font-weight: 800; color: var(--muted); margin-bottom: 6px; letter-spacing: .05em; }
.upd-notes { max-height: 24vh; overflow-y: auto; font-size: calc(12px * var(--font-scale, 1)); line-height: 1.7; color: var(--ink2); }
.upd-notes .upd-nh { font-weight: 800; color: var(--ink); margin-top: 6px; }
.upd-notes .upd-nb { padding-left: 2px; }
.upd-notes > div:first-child { margin-top: 0; }
.upd-muted { font-size: calc(11.5px * var(--font-scale, 1)); color: var(--muted); line-height: 1.6; }
.upd-links { display: flex; flex-wrap: wrap; gap: 6px 12px; margin: 10px 0 12px; font-size: calc(11.5px * var(--font-scale, 1)); font-weight: 700; }
.upd-links a { color: var(--b600); text-decoration: underline; text-underline-offset: 2px; }
.upd-msg { margin: 8px 0 0; font-size: calc(11.5px * var(--font-scale, 1)); line-height: 1.6; color: var(--ink2); }
.upd-msg.bad { color: var(--bad); } .upd-msg.ok { color: var(--ok); }
.upd-hint, .upd-onlysuper, .upd-foot { margin: 8px 0 0; font-size: calc(10.5px * var(--font-scale, 1)); line-height: 1.7; color: var(--muted); }
.upd-onlysuper { padding: 8px 10px; border: 1px solid var(--line); border-radius: 10px; background: var(--card2); }
.upd-latest { padding: 10px 12px; border: 1px solid color-mix(in srgb, var(--ok) 35%, var(--line)); border-radius: 11px; background: color-mix(in srgb, var(--ok) 10%, var(--card)); color: var(--ok); font-size: calc(12.5px * var(--font-scale, 1)); font-weight: 700; line-height: 1.6; }
.upd-actions { display: flex; gap: 8px; margin-top: 14px; }
.upd-actions .btn { flex: 1; }
.upd-foot { margin-top: 10px; }
/* 手机端整体收紧（2026-12-17 用户反馈弹窗太大）：标题、版本行、日志、按钮全部紧凑尺寸 */
@media (max-width: 767px) {
  .upd-mask { padding: 10px; }
  .upd-sheet { max-width: 420px; max-height: 84vh; max-height: 84dvh; padding: 11px 12px 10px; border-radius: 14px; }
  .upd-head h3 { font-size: calc(14.5px * var(--font-scale, 1)); }
  .upd-x { width: 26px; height: 26px; font-size: 18px; }
  .upd-vers { gap: 6px; margin: 7px 0 8px; }
  .upd-vers > div { padding: 5px 8px; border-radius: 9px; font-size: calc(9.5px * var(--font-scale, 1)); gap: 6px; }
  .upd-vers > div span { white-space: nowrap; }
  .upd-vers b { font-size: calc(11px * var(--font-scale, 1)); min-width: 0; overflow-wrap: anywhere; text-align: right; }
  .upd-error { margin-bottom: 8px; font-size: calc(10.5px * var(--font-scale, 1)); }
  .upd-new { padding: 6px 9px; border-radius: 9px; font-size: calc(11px * var(--font-scale, 1)); line-height: 1.55; }
  .upd-name { margin-top: 6px; font-size: calc(10px * var(--font-scale, 1)); }
  .upd-notes-box { margin-top: 8px; padding: 7px 9px; border-radius: 9px; }
  .upd-label { font-size: calc(9.5px * var(--font-scale, 1)); margin-bottom: 4px; }
  .upd-notes { max-height: 30vh; font-size: calc(10.5px * var(--font-scale, 1)); line-height: 1.65; }
  .upd-muted { font-size: calc(10.5px * var(--font-scale, 1)); }
  .upd-links { margin: 7px 0 9px; gap: 4px 10px; font-size: calc(10.5px * var(--font-scale, 1)); }
  .upd-msg { margin-top: 6px; font-size: calc(10.5px * var(--font-scale, 1)); }
  .upd-hint, .upd-onlysuper, .upd-foot { margin-top: 6px; font-size: calc(9.5px * var(--font-scale, 1)); line-height: 1.6; }
  .upd-onlysuper { padding: 6px 8px; border-radius: 8px; }
  .upd-latest { padding: 7px 10px; border-radius: 9px; font-size: calc(11.5px * var(--font-scale, 1)); }
  .upd-actions { gap: 6px; margin-top: 9px; }
  .upd-actions .btn { height: 32px; padding: 0 10px; border-radius: 9px; font-size: calc(11.5px * var(--font-scale, 1)); }
  .upd-foot { margin-top: 8px; }
}
</style>
