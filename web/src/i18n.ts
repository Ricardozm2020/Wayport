import { createContext, useContext } from 'react'

export type Lang = 'en' | 'zh'

const dict = {
  overview: ['Overview', '总览'],
  capabilities: ['Capabilities', '能力目录'],
  consumers: ['Consumers', '调用方'],
  calls: ['Recent calls', '最近调用'],
  range: ['Time range', '时间范围'],
  last1h: ['1 hour', '1 小时'],
  last24h: ['24 hours', '24 小时'],
  last7d: ['7 days', '7 天'],
  totalCalls: ['Calls', '调用次数'],
  errorRate: ['Error rate', '错误率'],
  p95: ['P95 latency', 'P95 耗时'],
  active: ['Active capabilities', '活跃能力'],
  of: ['of', '/'],
  callsOverTime: ['Calls over time', '调用趋势'],
  topCaps: ['Most used capabilities', '最常用的能力'],
  topConsumers: ['Top consumers', '调用最多的应用'],
  idle: ['Unused in this range', '本时段无人调用'],
  idleNone: ['Every capability was called.', '所有能力都有调用。'],
  name: ['Name', '名称'],
  adapter: ['Adapter', '适配器'],
  owner: ['Owner', '负责人'],
  tags: ['Tags', '标签'],
  errors: ['Errors', '错误'],
  latency: ['Latency', '耗时'],
  tokens: ['Tokens', 'Token'],
  access: ['Access', '可调用能力'],
  allCaps: ['All capabilities', '全部能力'],
  rateLimit: ['Rate limit', '限流'],
  perMin: ['/min', '次/分'],
  unlimited: ['Unlimited', '不限'],
  key: ['Key', '密钥'],
  time: ['Time', '时间'],
  consumer: ['Consumer', '调用方'],
  capability: ['Capability', '能力'],
  api: ['API', '接口'],
  status: ['Status', '状态'],
  ok: ['OK', '成功'],
  failed: ['Failed', '失败'],
  signIn: ['Sign in', '登录'],
  adminKey: ['Admin key', '管理员密钥'],
  signInHint: ['Enter the admin key set by admin_key_env. In demo mode it is demo-admin.', '输入 admin_key_env 指定的管理员密钥。演示模式下是 demo-admin。'],
  badKey: ['That key was not accepted.', '密钥不正确。'],
  signOut: ['Sign out', '退出'],
  description: ['Description', '描述'],
  endpoint: ['Upstream', '上游地址'],
  options: ['Options', '配置项'],
  callWith: ['Call it with', '调用方式'],
  showTable: ['Show as table', '以表格查看'],
  showChart: ['Show as chart', '以图表查看'],
  bucketStart: ['Starting', '开始时间'],
  readOnly: ['Read-only: capabilities and consumers come from the config file. Editing in the UI comes with persistence.', '只读：能力和调用方来自配置文件。界面内编辑会在加入持久化后提供。'],
  noData: ['No calls in this range.', '这个时间段没有调用。'],
  loading: ['Loading…', '加载中…'],
  healthy: ['Healthy', '正常'],
  elevated: ['Elevated', '偏高'],
  high: ['High', '过高'],
  theme: ['Theme', '主题'],
  version: ['Version', '版本'],
} satisfies Record<string, [string, string]>

export type Key = keyof typeof dict

export const LangContext = createContext<Lang>('en')

export function useT() {
  const lang = useContext(LangContext)
  return (k: Key) => dict[k][lang === 'en' ? 0 : 1]
}

export function detectLang(): Lang {
  try {
    const saved = localStorage.getItem('wayport.lang')
    if (saved === 'en' || saved === 'zh') return saved
  } catch {
    /* ignore */
  }
  return navigator.language.toLowerCase().startsWith('zh') ? 'zh' : 'en'
}
