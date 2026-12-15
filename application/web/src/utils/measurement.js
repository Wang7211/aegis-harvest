export const measurementValues = (m) => [
  m.source,
  m.actor,
  String(m.count),
  number(m.min),
  number(m.max),
  m.plainHash
]
const number = (n) => (n === 0 ? '0' : n.toFixed(6).replace(/\.?0+$/, ''))
export function temperatureRange(text) {
  const rows = text
      .trim()
      .split(/\r?\n/)
      .map((line) => line.split(',')),
    column = rows[0]?.findIndex((s) => /^(temperature|温度)$/i.test(s.trim()))
  if (column < 0 || rows.length < 2)
    throw new Error('温度 CSV 需包含 temperature 或 温度 列及至少一条记录')
  let min = Infinity,
    max = -Infinity,
    count = 0
  for (const row of rows.slice(1).filter((r) => r.some((s) => s.trim()))) {
    const cell = row[column]?.trim(),
      value = Number(cell)
    if (
      !cell ||
      !/^[+-]?(?:\d+\.?\d*|\.\d+)(?:[eE][+-]?\d+)?$/.test(cell) ||
      !Number.isFinite(value) ||
      Math.abs(value) > 1e6 ||
      Math.abs(value * 1e6 - Math.round(value * 1e6)) > 0.00001
    )
      throw new Error('温度 CSV 包含空值或非法数字')
    min = Math.min(min, value)
    max = Math.max(max, value)
    count++
  }
  if (!count || count > 1000000) throw new Error('温度 CSV 需包含 1 至 1000000 条记录')
  return { min, max, count }
}
