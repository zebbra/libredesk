<template>
  <div class="space-y-2">
    <div v-if="!loading && links.length === 0" class="text-center text-sm text-muted-foreground py-2">
      {{ t('conversation.links.empty') }}
    </div>
    <div v-for="link in links" :key="link.uuid" class="flex items-start gap-1">
      <router-link
        :to="{ name: $route.name, params: { ...$route.params, uuid: link.uuid } }"
        class="block flex-1 min-w-0 p-2 rounded-md hover:bg-accent/40"
      >
        <span class="sidebar-label block">{{ linkLabel(link) }} · #{{ link.reference_number }} · {{ link.status }}</span>
        <span class="sidebar-value font-medium truncate block" :title="link.subject">{{ link.subject }}</span>
      </router-link>
    </div>
  </div>
</template>

<script setup>
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import api from '@main/api'
import { useConversationStore } from '@main/stores/conversation'
import { useEmitter } from '@main/composables/useEmitter'
import { EMITTER_EVENTS } from '@main/constants/emitterEvents.js'

const { t } = useI18n()
const conversationStore = useConversationStore()
const emitter = useEmitter()

const links = ref([])
const loading = ref(false)

const linkLabel = (link) => {
  if (link.link_type === 'merged') {
    return link.outgoing ? t('conversation.links.mergedInto') : t('conversation.links.mergedFrom')
  }
  return t('conversation.links.related')
}

const toastError = (error) =>
  emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
    variant: 'destructive',
    description: handleHTTPError(error).message
  })

const fetchLinks = async (uuid) => {
  if (!uuid) return
  loading.value = true
  try {
    const resp = await api.getConversationLinks(uuid)
    if (conversationStore.current?.uuid === uuid) links.value = resp.data.data || []
  } catch (error) {
    toastError(error)
  } finally {
    loading.value = false
  }
}

watch(
  () => conversationStore.current?.uuid,
  (uuid) => {
    links.value = []
    fetchLinks(uuid)
  },
  { immediate: true }
)
</script>
