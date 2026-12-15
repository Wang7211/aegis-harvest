import { describe, expect, it } from 'vitest'
import {
  businessActions,
  normalStatus,
  stages,
  statuses,
  stepState,
  timeLabel
} from '@/utils/business'

const participants = { farmer: 'f', quality: 'q', factory: 'p', logistics: 'l', shop: 's' }
const batch = (status) => ({ status, participants })
const available = (kind, status, overrides = {}) =>
  businessActions(batch(status), { org: participants[kind], ...overrides }, { kind }, true)

describe('five-stage business navigation and permissions', () => {
  it('names the accepted business stages in order', () => {
    expect(stages.map((s) => s.name)).toEqual([
      '原料供应',
      '质量检验',
      '生产加工',
      '物流运输',
      '销售接收'
    ])
  })
  it.each([
    ['quality', 'pending_inspection', ['inspect.pass', 'inspect.fail']],
    ['quality', 'inspection_failed', ['inspect.repass', 'inspect.refail']],
    ['factory', 'inspection_passed', ['process']],
    ['logistics', 'processed', ['dispatch']],
    ['shop', 'in_transit', ['receive']],
    ['shop', 'received', []],
    ['shop', 'on_sale', []],
    ['factory', 'pending_inspection', []],
    ['quality', 'frozen', []],
    ['logistics', 'recalled', []]
  ])('%s at %s sees only permitted actions', (role, status, expected) => {
    expect(available(role, status)).toEqual(expected)
  })
  it('hides confirmations from unrelated and ineligible members', () => {
    expect(available('quality', 'pending_inspection', { org: 'other' })).toEqual([])
    expect(businessActions(batch('in_transit'), { org: 's' }, { kind: 'shop' }, false)).toEqual([])
  })
  it('sales reception finishes all five steps in one confirmation', () => {
    expect(stages.map((_, i) => stepState(batch('received'), i))).toEqual(Array(5).fill('done'))
    expect(statuses.received).toBe(statuses.on_sale)
  })
  it('freezing retains the suspended business stage without enabling actions', () => {
    expect(normalStatus({ ...batch('frozen'), beforeFreeze: 'in_transit' })).toBe('in_transit')
    expect(stepState({ ...batch('frozen'), beforeFreeze: 'in_transit' }, 3)).toBe('current')
  })
  it('recall shows the last completed stage after an earlier freeze was released', () => {
    const recalled = {
      ...batch('recalled'),
      beforeFreeze: 'in_transit',
      events: [
        { action: 'dispatch' },
        { action: 'freeze' },
        { action: 'release' },
        { action: 'receive' },
        { action: 'recall' }
      ]
    }
    expect(normalStatus(recalled)).toBe('received')
    expect(stepState(recalled, 4)).toBe('done')
  })
})

describe('workspace time display', () => {
  it('converts UTC audit timestamps to the same Beijing time as signed events', () => {
    expect(timeLabel('2026-12-01 11:58:26')).toBe(timeLabel('2026-12-01T11:58:26Z'))
    expect(timeLabel('2026-12-01T11:58:26Z')).toContain('19:58:26')
  })
  it('handles empty and invalid times', () => {
    expect(timeLabel('')).toBe('—')
    expect(timeLabel('bad')).toBe('—')
  })
})
