<template>
  <router-link
    v-if="origin"
    :to="{ name: $route.name, params: { ...$route.params, uuid: origin.uuid } }"
    class="text-xs text-muted-foreground underline-offset-2 hover:underline hover:text-foreground"
  >
    {{ $t('conversation.mergedFromTag', { ref: origin.referenceNumber }) }}
  </router-link>
</template>

<script setup>
import { computed } from 'vue'
import { useConversationStore } from '@main/stores/conversation'
import { mergedFrom } from './mergedMessages.js'

const props = defineProps({
  message: Object
})

const conversationStore = useConversationStore()
const origin = computed(() => mergedFrom(props.message, conversationStore.current?.uuid))
</script>
