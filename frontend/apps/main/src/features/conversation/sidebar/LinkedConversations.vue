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
      <Button
        v-if="link.link_type === 'related' && canWrite"
        variant="ghost"
        class="w-8 h-8 p-0 text-muted-foreground shrink-0"
        :aria-label="t('conversation.links.remove')"
        :title="t('conversation.links.remove')"
        @click="unlink(link)"
      >
        <X class="w-4 h-4" />
      </Button>
    </div>
    <Button v-if="canWrite" size="sm" variant="outline" class="w-full" @click="linkOpen = true">
      {{ t('conversation.links.add') }}
    </Button>
    <Dialog :open="linkOpen" @update:open="linkOpen = $event">
      <DialogContent class="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{{ t('conversation.links.add') }}</DialogTitle>
          <DialogDescription>{{ t('conversation.links.addDescription') }}</DialogDescription>
        </DialogHeader>
        <ConversationSearch
          v-if="linkOpen && conversationStore.current"
          :source-uuid="conversationStore.current.uuid"
          :disabled="saving"
          @select="(c) => link(c.uuid)"
        />
      </DialogContent>
    </Dialog>
  </div>
</template>

<script setup>
import { ref, computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { X } from 'lucide-vue-next'
import { Button } from '@shared-ui/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle
} from '@shared-ui/components/ui/dialog'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import api from '@main/api'
import { useConversationStore } from '@main/stores/conversation'
import { useUserStore } from '@main/stores/user'
import { useEmitter } from '@main/composables/useEmitter'
import { EMITTER_EVENTS } from '@main/constants/emitterEvents.js'
import { permissions as perms } from '@main/constants/permissions.js'
import ConversationSearch from '@main/features/conversation/ConversationSearch.vue'

const { t } = useI18n()
const conversationStore = useConversationStore()
const userStore = useUserStore()
const emitter = useEmitter()

const links = ref([])
const loading = ref(false)
const saving = ref(false)
const linkOpen = ref(false)
const canWrite = computed(() => userStore.can(perms.CONVERSATIONS_WRITE))

const linkLabel = (link) => {
  if (link.link_type === 'merged') {
    return link.outgoing ? t('conversation.links.mergedInto') : t('conversation.links.mergedFrom')
  }
  if (link.link_type === 'split') {
    return link.outgoing ? t('conversation.links.splitFrom') : t('conversation.links.splitTo')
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

const link = async (target) => {
  const uuid = conversationStore.current?.uuid
  if (!uuid || !target || saving.value) return
  saving.value = true
  try {
    await api.linkConversation(uuid, target)
    linkOpen.value = false
    await fetchLinks(uuid)
  } catch (error) {
    toastError(error)
  } finally {
    saving.value = false
  }
}

const unlink = async (l) => {
  const uuid = conversationStore.current?.uuid
  if (!uuid) return
  try {
    await api.unlinkConversation(uuid, l.uuid)
    await fetchLinks(uuid)
  } catch (error) {
    toastError(error)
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
