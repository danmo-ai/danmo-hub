import type { App } from 'vue'
import { installDanQingFeedback } from '@danqing/dq-shell'
import {
  DqActionCard,
  DqAlert,
  DqAppBar,
  DqButton,
  DqEmpty,
  DqIcon,
  DqIconButton,
  DqInput,
  DqMessageBubble,
  DqStack,
  DqSurfaceCard,
  DqTag,
  DqText,
  DqToolCard,
} from '@danqing/dq-shell'

const DQ_COMPONENTS = {
  DqActionCard,
  DqAlert,
  DqAppBar,
  DqButton,
  DqEmpty,
  DqIcon,
  DqIconButton,
  DqInput,
  DqMessageBubble,
  DqStack,
  DqSurfaceCard,
  DqTag,
  DqText,
  DqToolCard,
} as const

export function installDanQingUi(app: App) {
  installDanQingFeedback(app as never)
  for (const [name, component] of Object.entries(DQ_COMPONENTS)) {
    app.component(name, component as never)
  }
}
