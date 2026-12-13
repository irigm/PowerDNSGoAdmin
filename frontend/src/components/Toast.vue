<script setup>
import { useToastStore } from '../stores/toast.js'

const toast = useToastStore()
</script>

<template>
  <div class="fixed top-4 right-4 z-50 flex flex-col gap-2 max-w-sm">
    <TransitionGroup name="toast">
      <div
        v-for="t in toast.toasts"
        :key="t.id"
        :class="[
          'rounded-lg px-4 py-3 shadow-lg text-sm font-medium cursor-pointer',
          t.type === 'success' && 'bg-green-500 text-white',
          t.type === 'error' && 'bg-red-500 text-white',
          t.type === 'info' && 'bg-blue-500 text-white'
        ]"
        @click="toast.remove(t.id)"
      >
        {{ t.text }}
      </div>
    </TransitionGroup>
  </div>
</template>

<style scoped>
.toast-enter-active,
.toast-leave-active {
  transition: all 0.3s ease;
}
.toast-enter-from {
  opacity: 0;
  transform: translateX(30px);
}
.toast-leave-to {
  opacity: 0;
  transform: translateX(30px);
}
</style>
