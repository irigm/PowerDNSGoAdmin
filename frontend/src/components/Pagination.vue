<script setup>
defineProps({
  currentPage: { type: Number, default: 1 },
  totalPages: { type: Number, default: 1 }
})

defineEmits(['update:currentPage'])
</script>

<template>
  <div v-if="totalPages > 1" class="flex items-center justify-center gap-1 mt-4">
    <button
      class="px-3 py-1 text-sm rounded border border-gray-300 dark:border-gray-600 hover:bg-gray-100 dark:hover:bg-gray-700 disabled:opacity-50"
      :disabled="currentPage <= 1"
      @click="$emit('update:currentPage', currentPage - 1)"
    >
      &laquo;
    </button>
    <template v-for="p in totalPages" :key="p">
      <button
        v-if="p === 1 || p === totalPages || (p >= currentPage - 1 && p <= currentPage + 1)"
        :class="[
          'px-3 py-1 text-sm rounded border',
          p === currentPage
            ? 'bg-blue-600 text-white border-blue-600'
            : 'border-gray-300 dark:border-gray-600 hover:bg-gray-100 dark:hover:bg-gray-700'
        ]"
        @click="$emit('update:currentPage', p)"
      >
        {{ p }}
      </button>
      <span
        v-else-if="p === currentPage - 2 || p === currentPage + 2"
        class="px-1 text-sm text-gray-400"
      >
        ...
      </span>
    </template>
    <button
      class="px-3 py-1 text-sm rounded border border-gray-300 dark:border-gray-600 hover:bg-gray-100 dark:hover:bg-gray-700 disabled:opacity-50"
      :disabled="currentPage >= totalPages"
      @click="$emit('update:currentPage', currentPage + 1)"
    >
      &raquo;
    </button>
  </div>
</template>
