<template>
  <div class="p-box placeholder">
    <div class="p-muted">该模块尚未开发。当前按同一套「顶栏 + 左导航 + 右内容」框架，逐个功能接入。</div>
    <RouterLink to="/server/sites" class="placeholder-link">返回已实现的「网站」模块</RouterLink>
  </div>
</template>

<style scoped>
.placeholder { padding: 32px; display: flex; flex-direction: column; gap: 12px; align-items: flex-start; }
.placeholder-link { color: var(--p-primary); text-decoration: none; font-size: 16px; }
</style>
