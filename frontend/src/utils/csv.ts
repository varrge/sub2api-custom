/** 转义单元格，并给以公式字符开头的文本加单引号，防止表格软件把它当公式执行。 */
export function escapeCSVValue(value: unknown): string {
  if (value == null) return ''
  const str = String(value)
  if (typeof value === 'number' || str === '-') return str
  const escaped = str.replace(/"/g, '""')
  if (/^[=+\-@\t\r]/.test(str)) return `"'${escaped}"`
  if (/[,"\n\r]/.test(str)) return `"${escaped}"`
  return str
}

/** 下载 CSV；带 BOM，Excel 才能正确识别中文。 */
export function downloadCSV(filename: string, headers: string[], rows: unknown[][]): void {
  const content = [headers, ...rows].map((row) => row.map(escapeCSVValue).join(',')).join('\n')
  const url = window.URL.createObjectURL(new Blob(['\uFEFF' + content], { type: 'text/csv;charset=utf-8;' }))
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  link.click()
  window.URL.revokeObjectURL(url)
}
