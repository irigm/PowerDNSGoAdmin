<script setup>
defineProps({
  rows: { type: Number, default: 5 },
  cols: { type: Number, default: 4 }
})
</script>

<template>
  <div class="space-y-3">
    <div v-for="r in rows" :key="r" class="flex gap-4">
      <div
        v-for="c in cols"
        :key="c"
        class="h-4 flex-1 animate-pulse rounded bg-gray-200 dark:bg-gray-700"
      />
    </div>
  </div>
</template>
