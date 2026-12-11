<template>
  <div class="text-center">
    <div class="text-muted-foreground text-sm">
      <router-link
        v-if="message.meta?.linked_conversation_uuid"
        :to="{ name: $route.name, params: { ...$route.params, uuid: message.meta.linked_conversation_uuid } }"
        class="underline-offset-2 hover:underline hover:text-foreground"
      >
        {{ message.content }}
      </router-link>
      <template v-else>{{ message.content }}</template>
      <MergedFromTag :message="message" class="ml-1" />
      <Tooltip>
        <TooltipTrigger>
          <span class="text-xs ml-1">{{ format(message.updated_at, 'h:mm a') }}</span>
        </TooltipTrigger>
        <TooltipContent>
          <p>
            {{ format(message.updated_at, "MMMM dd, yyyy 'at' HH:mm") }}
          </p>
        </TooltipContent>
      </Tooltip>
    </div>
  </div>
</template>

<script setup>
import { format } from 'date-fns'
import { Tooltip, TooltipContent, TooltipTrigger } from '@shared-ui/components/ui/tooltip'
import MergedFromTag from './MergedFromTag.vue'

defineProps({
  message: Object
})
</script>
