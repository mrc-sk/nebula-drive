import type { DesignNode, DesignPage } from './types'

function esc(s: string): string {
  return String(s ?? '').replace(/\\/g, '\\\\').replace(/"/g, '&quot;').replace(/\{/g, '&#123;').replace(/\}/g, '&#125;')
}

function styleObj(css: Record<string, string | number>): string {
  const entries = Object.entries(css).filter(([, v]) => v !== '' && v !== undefined && v !== null)
  if (!entries.length) return ''
  return ' style={{ ' + entries.map(([k, v]) => `${k}: ${typeof v === 'number' ? v : JSON.stringify(v)}`).join(', ') + ' }}'
}

function renderNode(node: DesignNode, indent: string): string {
  const p = node.props || {}
  const pad = indent
  switch (node.type) {
    case 'heading': {
      const tag = ['h1', 'h2', 'h3'].includes(p.level) ? p.level : 'h2'
      return `${pad}<${tag}${styleObj({ color: p.color, textAlign: p.align, fontWeight: 700 })}>${esc(p.text)}</${tag}>`
    }
    case 'text':
      return `${pad}<p${styleObj({ color: p.color, fontSize: p.size, textAlign: p.align, lineHeight: 1.7 })}>${esc(p.text)}</p>`
    case 'button': {
      const variant = p.variant === 'secondary' ? 'bg-white/10 text-white hover:bg-white/20'
        : p.variant === 'outline' ? 'border border-white/25 text-white hover:bg-white/10'
        : 'bg-gradient-to-r from-nebula-500/80 to-cyan-glow/70 text-white'
      const cls = `inline-flex items-center justify-center rounded-xl px-5 py-2.5 text-sm font-medium ${variant} ${p.fullWidth ? 'w-full' : ''}`
      return p.href
        ? `${pad}<a href=${JSON.stringify(p.href)} className=${JSON.stringify(cls)}>${esc(p.text)}</a>`
        : `${pad}<span className=${JSON.stringify(cls)}>${esc(p.text)}</span>`
    }
    case 'image':
      return p.src
        ? `${pad}<img src=${JSON.stringify(p.src)} alt=${JSON.stringify(p.alt)} className="w-full"${styleObj({ height: p.height, borderRadius: p.radius, objectFit: p.fit })} />`
        : `${pad}{/* 图片占位：请在属性面板填写图片地址 */}`
    case 'divider':
      return `${pad}<hr${styleObj({ borderTop: `1px solid ${p.color}`, margin: `${p.spacing}px 0` })} />`
    case 'stat':
      return [
        `${pad}<div className="rounded-2xl border border-white/10 bg-white/5 p-5">`,
        `${pad}  <div className="text-3xl font-semibold" style={{ color: ${JSON.stringify(p.accent)} }}>${esc(p.value)}</div>`,
        `${pad}  <div className="mt-1 text-xs text-slate-400">${esc(p.label)}</div>`,
        `${pad}</div>`,
      ].join('\n')
    case 'linkList': {
      const items = String(p.items || '').split('\n').map((l) => l.trim()).filter(Boolean)
      const lines = [
        `${pad}<div className="rounded-2xl border border-white/10 bg-white/5 p-5">`,
        `${pad}  <div className="mb-3 text-sm font-semibold text-white">${esc(p.title)}</div>`,
      ]
      for (const line of items) {
        const [label, href] = line.split('|').map((s) => s.trim())
        lines.push(`${pad}  <a href=${JSON.stringify(href || '#')} className="flex items-center justify-between rounded-lg px-2 py-2 text-sm text-slate-300 hover:bg-white/10 hover:text-white">`)
        lines.push(`${pad}    <span>${esc(label)}</span><span className="text-slate-600">→</span>`)
        lines.push(`${pad}  </a>`)
      }
      lines.push(`${pad}</div>`)
      return lines.join('\n')
    }
    case 'card': {
      const lines = [
        `${pad}<div${styleObj({ background: p.background, padding: p.padding, borderRadius: p.radius })}>`,
        `${pad}  <div className="mb-3 text-base font-semibold text-white">${esc(p.title)}</div>`,
      ]
      for (const c of node.children || []) lines.push(renderNode(c, pad + '  '))
      lines.push(`${pad}</div>`)
      return lines.join('\n')
    }
    case 'container': {
      const lines = [
        `${pad}<div${styleObj({
          display: 'flex', flexDirection: p.direction === 'horizontal' ? 'row' : 'column',
          gap: p.gap, padding: p.padding, background: p.background, borderRadius: 12,
        })}>`,
      ]
      for (const c of node.children || []) lines.push(renderNode(c, pad + '  '))
      lines.push(`${pad}</div>`)
      return lines.join('\n')
    }
    case 'grid': {
      const lines = [`${pad}<div${styleObj({ display: 'grid', gridTemplateColumns: `repeat(${p.columns}, minmax(0,1fr))`, gap: p.gap })}>`]
      for (const c of node.children || []) lines.push(renderNode(c, pad + '  '))
      lines.push(`${pad}</div>`)
      return lines.join('\n')
    }
    default:
      return ''
  }
}

/** 导出为可直接放进 src/pages/ 的 React 组件源码。 */
export function generateTSX(page: DesignPage): string {
  const name = page.name.replace(/[^A-Za-z0-9\u4e00-\u9fa5]/g, '') || 'DesignedPage'
  const body = page.nodes.map((n) => renderNode(n, '      ')).join('\n')
  return `// ${page.name} —— 由 NebulaDrive 可视化设计器生成
// 放置到 frontend/src/pages/${name}.tsx 即可作为正式版页面使用
import MainLayout from '../layouts/MainLayout'

export default function ${name}() {
  return (
    <MainLayout>
      <div className="mx-auto max-w-5xl space-y-4 p-4 md:p-8">
${body || '        {/* 空页面：在设计器里拖入控件 */}'}
      </div>
    </MainLayout>
  )
}
`
}

/** 导出为可重新导入的设计配置 JSON。 */
export function generateJSON(pages: DesignPage[]): string {
  return JSON.stringify(pages, null, 2)
}
