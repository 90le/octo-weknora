export type AutomationTriggerType = 'cron' | 'once'

export interface AutomationTrigger {
  type: AutomationTriggerType
  /** Five fields (minute first), six (seconds first) or a descriptor such as @daily. */
  expr?: string
  /** When a once trigger fires, RFC 3339. */
  at?: string
  /** IANA zone; empty means UTC. */
  timezone?: string
}
