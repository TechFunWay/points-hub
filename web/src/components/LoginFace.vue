<script setup>
// 登录页表情包：纯 SVG + CSS，不引外部图片；mood 由登录状态驱动。
// idle 待机 / curious 输入账号 / shy 输入密码（捂眼）/ thinking 校验中 / error 密码错误 / happy 登录成功
defineProps({ mood: { type: String, default: 'idle' } });
</script>

<template>
  <div class="login-face" :class="'m-' + mood" aria-hidden="true">
    <svg viewBox="0 0 120 120" class="face-svg">
      <defs>
        <linearGradient id="faceGrad" x1="18" y1="14" x2="104" y2="110" gradientUnits="userSpaceOnUse">
          <stop stop-color="#6366f1" />
          <stop offset=".55" stop-color="#4f46e5" />
          <stop offset="1" stop-color="#7c3aed" />
        </linearGradient>
        <radialGradient id="faceShine" cx=".28" cy=".18" r=".7">
          <stop stop-color="#fff" stop-opacity=".38" />
          <stop offset="1" stop-color="#fff" stop-opacity="0" />
        </radialGradient>
      </defs>

      <circle cx="60" cy="62" r="46" fill="url(#faceGrad)" />
      <circle cx="60" cy="62" r="46" fill="url(#faceShine)" />

      <!-- 待机：圆眼 + 微笑 -->
      <g v-if="mood === 'idle'" class="eyes-idle">
        <ellipse cx="45" cy="56" rx="5.4" ry="6.4" fill="#fff" />
        <ellipse cx="75" cy="56" rx="5.4" ry="6.4" fill="#fff" />
        <circle cx="46.5" cy="57.5" r="2.3" fill="#2b2450" />
        <circle cx="76.5" cy="57.5" r="2.3" fill="#2b2450" />
        <path d="M49 74q11 8 22 0" stroke="#fff" stroke-width="4.2" stroke-linecap="round" fill="none" />
      </g>

      <!-- 输入账号：眼珠看向输入框 -->
      <g v-else-if="mood === 'curious'">
        <ellipse cx="46" cy="55" rx="5.4" ry="6.4" fill="#fff" />
        <ellipse cx="76" cy="55" rx="5.4" ry="6.4" fill="#fff" />
        <circle cx="49.5" cy="55.5" r="2.4" fill="#2b2450" />
        <circle cx="79.5" cy="55.5" r="2.4" fill="#2b2450" />
        <circle cx="61" cy="76" r="3.6" fill="#fff" opacity=".92" />
      </g>

      <!-- 输入密码：闭眼 + 捂脸，不偷看 -->
      <g v-else-if="mood === 'shy'">
        <path d="M39 56q7-7 14 0" stroke="#fff" stroke-width="3.6" stroke-linecap="round" fill="none" />
        <path d="M67 56q7-7 14 0" stroke="#fff" stroke-width="3.6" stroke-linecap="round" fill="none" />
        <path d="M50 75q10 6 20 0" stroke="#fff" stroke-width="3.8" stroke-linecap="round" fill="none" />
        <circle cx="33" cy="68" r="6" fill="#fb7185" opacity=".55" />
        <circle cx="87" cy="68" r="6" fill="#fb7185" opacity=".55" />
      </g>

      <!-- 校验中：眼珠上翻 + 省略号 -->
      <g v-else-if="mood === 'thinking'">
        <ellipse cx="45" cy="54" rx="5.2" ry="6.2" fill="#fff" />
        <ellipse cx="75" cy="54" rx="5.2" ry="6.2" fill="#fff" />
        <circle cx="45" cy="51.5" r="2.2" fill="#2b2450" />
        <circle cx="75" cy="51.5" r="2.2" fill="#2b2450" />
        <path d="M52 76h16" stroke="#fff" stroke-width="3.6" stroke-linecap="round" />
        <g class="dots" fill="#fff">
          <circle cx="96" cy="40" r="2.6" /><circle cx="104" cy="34" r="2" /><circle cx="110" cy="28" r="1.5" />
        </g>
      </g>

      <!-- 密码错误：X 眼 + 波浪嘴 + 眼泪 -->
      <g v-else-if="mood === 'error'">
        <path d="M39 51l12 12M51 51L39 63" stroke="#fff" stroke-width="4" stroke-linecap="round" />
        <path d="M69 51l12 12M81 51L69 63" stroke="#fff" stroke-width="4" stroke-linecap="round" />
        <path d="M47 78q6-6 13 0t13 0" stroke="#fff" stroke-width="3.8" stroke-linecap="round" fill="none" />
        <path class="tear" d="M37 66c0 3.4 2.6 6 5.6 6s5.6-2.6 5.6-6c0-3-5.6-9-5.6-9s-5.6 6-5.6 9z" fill="#a5f3fc" opacity=".9" />
      </g>

      <!-- 成功：弯弯眼 + 大笑 -->
      <g v-else-if="mood === 'happy'">
        <path d="M39 57q6-8 13 0" stroke="#fff" stroke-width="4" stroke-linecap="round" fill="none" />
        <path d="M68 57q6-8 13 0" stroke="#fff" stroke-width="4" stroke-linecap="round" fill="none" />
        <path d="M45 71q15 16 30 0z" fill="#fff" />
        <path d="M45 71q15 16 30 0" stroke="#fff" stroke-width="3.4" stroke-linecap="round" fill="none" />
        <circle cx="33" cy="66" r="5" fill="#fb7185" opacity=".5" />
        <circle cx="87" cy="66" r="5" fill="#fb7185" opacity=".5" />
      </g>
    </svg>
  </div>
</template>
