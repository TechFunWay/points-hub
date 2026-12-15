<script setup>
import { onMounted } from 'vue';
import { loadLoginSecurity } from './security.js';
// 每个页面（含登录、查询码、扫码落地、成员端）启动都拉一次公开配置，
// 让浏览器标题与站点品牌立即跟随系统配置里的站点名称。
onMounted(() => { loadLoginSecurity(); });
</script>
<template>
  <router-view />
</template>
