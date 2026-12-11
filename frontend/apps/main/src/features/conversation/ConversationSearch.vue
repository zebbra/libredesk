<template>
  <div class="space-y-2">
    <Input
      v-model="term"
      :placeholder="t('conversation.search.placeholder')"
      :aria-label="t('conversation.search.placeholder')"
      autofocus
      @keydown.down.prevent="focusResult(0)"
      @keydown.enter.prevent="selectTopResult"
    />
    <div ref="list" class="max-h-80 overflow-y-auto space-y-1">
      <p v-if="loading && !results.length" class="text-xs text-muted-foreground p-2">
        {{ t('globals.terms.loading') }}
      </p>
      <p v-else-if="!results.length" class="text-xs text-muted-foreground p-2">
        {{ sameInbox ? t('conversation.search.emptySameInbox') : t('conversation.search.empty') }}
      </p>
      <button
        v-for="(c, i) in results"
        :key="c.uuid"
        type="button"
        class="block w-full text-left p-2 rounded-md hover:bg-accent/40 focus-visible:bg-accent/40 focus-visible:outline-none text-sm disabled:opacity-50"
        :disabled="disabled"
        @click="emit('select', c)"
        @keydown.down.prevent="focusResult(i + 1)"
        @keydown.up.prevent="focusResult(i - 1)"
      >
        <span class="flex items-baseline gap-2">
          <span class="text-xs text-muted-foreground tabular-nums">#{{ c.reference_number }}</span>
          <span class="font-medium truncate">{{ c.subject || '—' }}</span>
        </span>
        <span class="flex gap-2 text-xs text-muted-foreground">
          <span class="truncate">{{ contactName(c) }}</span>
          <span v-if="c.status">· {{ c.status }}</span>
          <span v-if="!sameInbox && c.inbox_name" class="truncate">· {{ c.inbox_name }}</span>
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

// Searches conversations to merge or link the source into, by reference number, subject or contact:
// with sameInbox those of the source's inbox it can be merged into, otherwise those of any inbox that
// are not linked to it yet.
const props = defineProps({
  sourceUuid: { type: String, required: true },
  sameInbox: { type: Boolean, default: false },
  disabled: { type: Boolean, default: false }
})
const emit = defineEmits(['select'])
const { t } = useI18n()
const emitter = useEmitter()

const term = ref('')
const results = ref([])
const loading = ref(false)
const list = ref(null)
let latest = 0
let resultsTerm = null

const search = async () => {
  const id = ++latest
  const q = term.value.trim()
  loading.value = true
  try {
    const fetchCandidates = props.sameInbox ? api.getMergeCandidates : api.getLinkCandidates
    const resp = await fetchCandidates(props.sourceUuid, q)
    if (id === latest) {
      results.value = resp.data.data || []
      resultsTerm = q
    }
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

// Enter picks the best match, e.g. the conversation of a typed reference number, once its results are in.
const selectTopResult = () => {
  if (props.disabled || resultsTerm !== term.value.trim() || !results.value.length) return
  emit('select', results.value[0])
}

const focusResult = (index) => {
  const buttons = list.value?.querySelectorAll('button') || []
  if (index < 0) list.value?.previousElementSibling?.focus()
  else buttons[index]?.focus()
}

watch(term, searchDebounced)
watch(() => props.sourceUuid, search, { immediate: true })
</script>
