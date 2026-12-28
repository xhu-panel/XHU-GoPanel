<script setup>
import TopBar from './TopBar.vue'
import SideMenu from './SideMenu.vue'
</script>

<template>
  <div class="app-shell">
    <SideMenu />
    <div class="app-right">
      <TopBar />
      <main class="app-content">
        <RouterView />
      </main>
    </div>
  </div>
</template>

<style scoped>
.app-shell {
  height: 100%;
  display: flex;
  background: var(--p-content);
}
.app-right {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
}
.app-content {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: var(--p-gap);
}
</style>
