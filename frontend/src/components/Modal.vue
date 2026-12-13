<script setup>
defineProps({
  show: { type: Boolean, default: false },
  title: { type: String, default: '' },
  maxWidth: { type: String, default: 'max-w-lg' }
})

defineEmits(['close'])
</script>

<template>
  <Teleport to="body">
    <div
      v-if="show"
      class="fixed inset-0 z-50 flex items-center justify-center p-4"
      @click.self="$emit('close')"
    >
      <div class="fixed inset-0 bg-black/50" @click="$emit('close')" />
      <div
        :class="[
          'relative z-10 w-full rounded-lg bg-white p-6 shadow-xl dark:bg-gray-800',
          maxWidth
        ]"
      >
        <div class="mb-4 flex items-center justify-between">
          <h3 class="text-lg font-semibold">{{ title }}</h3>
          <button
            class="text-gray-400 hover:text-gray-600 dark:hover:text-gray-300"
            @click="$emit('close')"
          >
            &times;
          </button>
        </div>
        <slot />
      </div>
    </div>
  </Teleport>
</template>
