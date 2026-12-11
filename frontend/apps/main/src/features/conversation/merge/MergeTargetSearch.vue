<template>
  <div class="space-y-2">
    <Input
      v-model="term"
      :placeholder="t('conversation.mergeSearchPlaceholder')"
      :aria-label="t('conversation.mergeSearchPlaceholder')"
      autofocus
    />
    <div class="max-h-80 overflow-y-auto space-y-1">
      <p v-if="loading && !results.length" class="text-xs text-muted-foreground p-2">
        {{ t('globals.terms.loading') }}
      </p>
      <p v-else-if="!results.length" class="text-xs text-muted-foreground p-2">
        {{ t('conversation.mergeSearchEmpty') }}
      </p>
      <button
        v-for="c in results"
        :key="c.uuid"
        type="button"
        class="block w-full text-left p-2 rounded-md hover:bg-accent/40 text-sm disabled:opacity-50"
        :disabled="disabled"
        @click="emit('select', c)"
      >
        <span class="flex items-baseline gap-2">
          <span class="text-xs text-muted-foreground tabular-nums">#{{ c.reference_number }}</span>
          <span class="font-medium truncate">{{ c.subject || '—' }}</span>
        </span>
        <span class="flex gap-2 text-xs text-muted-foreground">
          <span class="truncate">{{ contactName(c) }}</span>
          <span v-if="c.status">· {{ c.status }}</span>
          <span v-if="c.last_message_at" class="ml-auto whitespace-nowrap">
            {{ formatMessageTimestamp(c.last_message_at) }}
          </span>
        </span>
      </button>
    </div>
  </div>
</template>

<script setup>
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useDebounceFn } from '@vueuse/core'
import { Input } from '@shared-ui/components/ui/input'
import { formatMessageTimestamp } from '@shared-ui/utils/datetime.js'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import { EMITTER_EVENTS } from '@main/constants/emitterEvents.js'
import { useEmitter } from '@main/composables/useEmitter'
import api from '@main/api'

// Searches conversations of the source's inbox to merge into, by reference number, subject or contact.
const props = defineProps({
  sourceUuid: { type: String, required: true },
  disabled: { type: Boolean, default: false }
})
const emit = defineEmits(['select'])
const { t } = useI18n()
const emitter = useEmitter()

const term = ref('')
const results = ref([])
const loading = ref(false)
let latest = 0

const search = async () => {
  const id = ++latest
  loading.value = true
  try {
    const resp = await api.getMergeCandidates(props.sourceUuid, term.value.trim())
    if (id === latest) results.value = resp.data.data || []
  } catch (error) {
    if (id === latest) {
      emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
        variant: 'destructive',
        description: handleHTTPError(error).message
      })
    }
  } finally {
    if (id === latest) loading.value = false
  }
}
const searchDebounced = useDebounceFn(search, 250)

const contactName = (c) =>
  [c.contact?.first_name, c.contact?.last_name].filter(Boolean).join(' ') || c.contact?.email || ''

watch(term, searchDebounced)
watch(() => props.sourceUuid, search, { immediate: true })
</script>
