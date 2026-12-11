<template>
  <Dialog :open="open" @update:open="emit('update:open', $event)">
    <DialogContent class="sm:max-w-md">
      <DialogHeader>
        <DialogTitle>{{ t('conversation.bulkMerge.title', { count: selected.length }) }}</DialogTitle>
        <DialogDescription>{{ t('conversation.bulkMerge.description') }}</DialogDescription>
      </DialogHeader>
      <p v-if="mixedInboxes" class="text-sm text-destructive">
        {{ t('conversation.bulkMerge.mixedInboxes') }}
      </p>
      <RadioGroup v-else v-model="targetUUID" class="max-h-80 overflow-y-auto gap-1">
        <label
          v-for="c in selected"
          :key="c.uuid"
          class="flex items-start gap-3 p-2 rounded-md hover:bg-accent/40 cursor-pointer text-sm"
        >
          <RadioGroupItem :value="c.uuid" class="mt-1" />
          <span class="min-w-0">
            <span class="flex items-baseline gap-2">
              <span class="text-xs text-muted-foreground tabular-nums">#{{ c.reference_number }}</span>
              <span class="font-medium truncate">{{ c.subject || '—' }}</span>
            </span>
            <span class="block text-xs text-muted-foreground truncate">
              {{ contactName(c) }} · {{ formatMessageTimestamp(c.created_at) }}
            </span>
          </span>
        </label>
      </RadioGroup>
      <DialogFooter>
        <Button variant="outline" @click="emit('update:open', false)">
          {{ t('globals.messages.cancel') }}
        </Button>
        <Button :disabled="mixedInboxes || !targetUUID || merging" @click="mergeSelected">
          <Loader2 v-if="merging" class="w-4 h-4 mr-2 animate-spin" />
          {{ t('conversation.mergeAction') }}
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { Loader2 } from 'lucide-vue-next'
import { Button } from '@shared-ui/components/ui/button'
import { RadioGroup, RadioGroupItem } from '@shared-ui/components/ui/radio-group'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle
} from '@shared-ui/components/ui/dialog'
import { formatMessageTimestamp } from '@shared-ui/utils/datetime.js'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import { EMITTER_EVENTS } from '@main/constants/emitterEvents.js'
import { useEmitter } from '@main/composables/useEmitter'
import { useConversationStore } from '@/stores/conversation'
import api from '@main/api'

// Merges the selected conversations into the one picked as target, by default the oldest.
const props = defineProps({ open: { type: Boolean, default: false } })
const emit = defineEmits(['update:open'])
const { t } = useI18n()
const emitter = useEmitter()
const route = useRoute()
const router = useRouter()
const conversationStore = useConversationStore()

const merging = ref(false)
const targetUUID = ref('')

const selected = computed(() =>
  conversationStore.conversationsList
    .filter((c) => conversationStore.isSelected(c.uuid))
    .sort((a, b) => new Date(a.created_at) - new Date(b.created_at))
)
const mixedInboxes = computed(
  () =>
    new Set(selected.value.map((c) => c.inbox_name)).size > 1 ||
    selected.value.some((c) => c.inbox_channel !== 'email')
)

watch(
  () => props.open,
  (open) => {
    if (open) targetUUID.value = selected.value[0]?.uuid || ''
  }
)

const contactName = (c) =>
  [c.contact?.first_name, c.contact?.last_name].filter(Boolean).join(' ') || c.contact?.email || ''

// Each detail route is `<list route name>-conversation`.
const openConversation = (uuid) => {
  const name = String(route.name).replace(/-conversation$/, '') + '-conversation'
  router.push({ name, params: { ...route.params, uuid } })
}

const mergeSelected = async () => {
  const target = targetUUID.value
  const sources = selected.value.map((c) => c.uuid).filter((uuid) => uuid !== target)
  if (!target || !sources.length || merging.value) return
  merging.value = true
  let failed = null
  // One after another: every merge moves messages into the same target.
  for (const uuid of sources) {
    try {
      await api.mergeConversation(uuid, target)
      conversationStore.forgetConversation(uuid)
    } catch (error) {
      failed = error
    }
  }
  conversationStore.forgetConversation(target)
  merging.value = false
  emit('update:open', false)
  conversationStore.clearSelection()
  conversationStore.fetchFirstPageConversations()
  conversationStore.fetchSidebarCounts({ force: true })
  if (failed) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(failed).message
    })
  } else {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, { description: t('conversation.mergeSuccess') })
  }
  openConversation(target)
}
</script>
