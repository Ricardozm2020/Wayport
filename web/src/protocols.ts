import type { Capability } from './api'
import type { Key } from './i18n'

export type Protocol = 'OpenAI' | 'REST' | 'Dify' | 'A2A'

export type Operation = {
  label: Key
  path: string
  body?: Record<string, unknown>
  streamField?: 'stream' | 'response_mode'
  sessionHeader?: boolean
  query?: string
  resource?: 'messageId' | 'taskId'
}

export function operations(cap: Capability, protocol: Protocol): Operation[] {
  const id = encodeURIComponent(cap.id)
  const user = 'wayport-test'
  const schema = cap.input_schema
  const required = Array.isArray(schema?.required) ? schema.required.filter((key): key is string => typeof key === 'string') : []
  const properties = schema?.properties as Record<string, { type?: string; default?: unknown; examples?: unknown[] } | null> | undefined
  const inputs = Object.fromEntries(required.map((key) => {
    const prop = properties?.[key]
    const examples: Record<string, unknown> = { string: '', number: 0, integer: 0, boolean: false, object: {}, array: [] }
    return [key, prop?.default ?? prop?.examples?.[0] ?? examples[prop?.type ?? 'string'] ?? null]
  }))
  const messages = [{ role: 'user', content: 'Hello' }]
  const base = '/v1/capabilities/' + id
  if (protocol === 'OpenAI') return [
    { label: 'models', path: '/v1/models' },
    { label: 'chatCompletion', path: '/v1/chat/completions', body: { model: cap.id, messages, user, ...(cap.dify_mode || required.length ? { inputs } : {}) }, streamField: 'stream', sessionHeader: true },
  ]
  if (protocol === 'REST') return [
    { label: 'capDetail', path: base },
    { label: 'capList', path: '/v1/capabilities' },
    { label: 'invoke', path: base + '/invoke', body: { ...(cap.dify_mode === 'workflow' ? {} : { messages }), inputs, user }, streamField: 'stream' },
  ]
  if (protocol === 'A2A') return [{ label: 'agentCard', path: '/a2a/' + id + '/.well-known/agent-card.json' }]
  const native = '/dify/' + id + '/v1/'
  const ops: Operation[] = [
    { label: 'parameters', path: native + 'parameters', query: 'user=' + user },
    { label: 'appInfo', path: native + 'info' },
  ]
  if (cap.dify_mode === 'workflow') ops.push({
    label: 'runWorkflow', path: native + 'workflows/run', body: { inputs, user }, streamField: 'response_mode',
  })
  if (cap.dify_mode === 'chat') ops.push(
    { label: 'sendChat', path: native + 'chat-messages', body: { inputs, query: 'Hello', user }, streamField: 'response_mode' },
    { label: 'history', path: native + 'messages', query: 'user=' + user + '&conversation_id=' },
    { label: 'suggested', path: native + 'messages/{id}/suggested', resource: 'messageId', query: 'user=' + user },
    { label: 'stopTask', path: native + 'chat-messages/{id}/stop', resource: 'taskId', body: { user } },
  )
  return ops
}
