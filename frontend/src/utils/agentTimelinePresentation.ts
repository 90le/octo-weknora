export function attachReasoningToTools(events: any[], canAttach: (event: any) => boolean): any[] {
  const result: any[] = []
  for (let i = 0; i < events.length; i++) {
    const event = events[i]
    const next = events[i + 1]
    const content = typeof event?.content === 'string' ? event.content.trim() : ''
    if (event?.type === 'thinking' && !event.title && content && event.event_id
      && next?.type === 'tool_call' && next.tool_name !== 'thinking' && !next.reasoning
      && canAttach(event)) {
      result.push({ ...next, reasoning: { id: `reasoning-${event.event_id}`, content: event.content } })
      i++
      continue
    }
    result.push(event)
  }
  return result
}

/**
 * Keys of early timeline rows to fold while a run streams. The most recent
 * rows and anything still demanding attention stay visible; folding fewer
 * than `minFolded` rows would cost a row without saving one.
 */
export function earlierStepKeys(
  rows: { key: string, step: boolean, sticky: boolean }[],
  keepRecent = 3,
  minFolded = 2,
): string[] {
  const steps = rows.filter(row => row.step)
  const keys = steps.slice(0, Math.max(0, steps.length - keepRecent))
    .filter(row => !row.sticky)
    .map(row => row.key)
  return keys.length >= minFolded ? keys : []
}

/** Compact adjacent visible updates without crossing tools, prompts or answers. */
