<script setup lang="ts">
import { Monitor, Moon, Sun } from 'lucide-vue-next'
import { useTheme } from '@/shared/theme/theme'

const { preference, label, announcement, cycleTheme } = useTheme()
</script>

<template>
  <button
    type="button"
    class="theme-toggle"
    :aria-label="`当前外观：${label}，点击切换`"
    :title="`外观：${label}`"
    @click="cycleTheme"
  >
    <Monitor v-if="preference === 'system'" :size="20" />
    <Sun v-else-if="preference === 'light'" :size="20" />
    <Moon v-else :size="20" />
    <span class="sr-only">{{ label }}</span>
  </button>
  <Transition name="theme-toast">
    <div v-if="announcement" class="theme-toast" role="status" aria-live="polite">
      {{ announcement }}
    </div>
  </Transition>
</template>
