import { useState, type CSSProperties, type DragEvent, type ReactNode } from 'react'
import { REGISTRY } from './registry'
import type { ControlType, DesignNode } from './types'

export interface RendererCallbacks {
  onSelect?: (id: string | null) => void
  onDropNew?: (type: ControlType, parentId: string | null, index: number) => void
  onMove?: (id: string, parentId: string | null, index: number) => void
}

interface NodeProps {
  node: DesignNode
  interactive: boolean
  selectedId: string | null
  cb?: RendererCallbacks
  parentId: string | null
  index: number
}

function readDrag(e: DragEvent): { kind: 'new' | 'move'; value: string } | null {
  const kind = e.dataTransfer.getData('designer/kind')
  const value = e.dataTransfer.getData('designer/value')
  if (!kind || !value) return null
  return { kind: kind as 'new' | 'move', value }
}

/** 单个节点的交互外壳：选中、拖拽、插入指示线。 */
function NodeShell({ node, interactive, selectedId, cb, parentId, index, children }: NodeProps & { children: ReactNode }) {
  const [over, setOver] = useState(false)
  const [edge, setEdge] = useState<'before' | 'after' | null>(null)
  if (!interactive) return <>{children}</>

  const selected = selectedId === node.id
  const def = REGISTRY[node.type]

  const onDragOver = (e: DragEvent) => {
    if (!cb?.onDropNew && !cb?.onMove) return
    e.preventDefault()
    e.stopPropagation()
    e.dataTransfer.dropEffect = 'move'
    const rect = (e.currentTarget as HTMLElement).getBoundingClientRect()
    const vertical = def.container === false
    const ratio = vertical
      ? (e.clientY - rect.top) / rect.height
      : (e.clientX - rect.left) / rect.width
    setEdge(ratio < 0.5 ? 'before' : 'after')
    setOver(true)
  }

  const onDrop = (e: DragEvent) => {
    const d = readDrag(e)
    if (!d) return
    e.preventDefault()
    e.stopPropagation()
    const at = edge === 'before' ? index : index + 1
    if (d.kind === 'new') cb?.onDropNew?.(d.value as ControlType, parentId, at)
    else cb?.onMove?.(d.value, parentId, at)
    setOver(false)
    setEdge(null)
  }

  return (
    <div
      className={`relative rounded-xl transition ${selected ? 'ring-2 ring-cyan-glow' : over ? 'ring-1 ring-nebula-400' : 'ring-1 ring-transparent hover:ring-white/20'}`}
      draggable
      onDragStart={(e) => {
        e.dataTransfer.setData('designer/kind', 'move')
        e.dataTransfer.setData('designer/value', node.id)
        e.dataTransfer.effectAllowed = 'move'
        cb?.onSelect?.(node.id)
      }}
      onClick={(e) => { e.stopPropagation(); cb?.onSelect?.(node.id) }}
      onDragOver={onDragOver}
      onDragLeave={() => { setOver(false); setEdge(null) }}
      onDrop={onDrop}
    >
      {edge === 'before' && <div className="absolute -top-1 left-0 right-0 h-0.5 rounded bg-cyan-glow" />}
      {edge === 'after' && <div className="absolute -bottom-1 left-0 right-0 h-0.5 rounded bg-cyan-glow" />}
      {selected && (
        <span className="absolute -top-2 left-2 z-10 rounded bg-cyan-glow px-1.5 py-0.5 text-[9px] font-medium text-slate-900">
          {def.label}
        </span>
      )}
      <div className={selected ? 'pointer-events-none' : ''}>{children}</div>
    </div>
  )
}

/** 容器内部的放置区（追加到末尾），带事件隔离避免被外层节点抢走 drop。 */
function InnerDropZone({ parentId, cb }: { parentId: string; cb?: RendererCallbacks }) {
  const [over, setOver] = useState(false)
  if (!cb) return null
  return (
    <div
      className={`mt-1 rounded-lg border border-dashed py-2 text-center text-[10px] transition ${
        over ? 'border-cyan-glow bg-cyan-glow/10 text-cyan-200' : 'border-white/15 text-slate-500'
      }`}
      onDragOver={(e) => { e.preventDefault(); e.stopPropagation(); setOver(true) }}
      onDragLeave={() => setOver(false)}
      onDrop={(e) => {
        const d = readDrag(e)
        if (!d) return
        e.preventDefault()
        e.stopPropagation()
        if (d.kind === 'new') cb.onDropNew?.(d.value as ControlType, parentId, 9999)
        else cb.onMove?.(d.value, parentId, 9999)
        setOver(false)
      }}
    >
      拖到此处放入内部
    </div>
  )
}

function renderControl(node: DesignNode, inner: ReactNode): ReactNode {
  const p = node.props || {}
  switch (node.type) {
    case 'heading': {
      const style: CSSProperties = { color: p.color, textAlign: p.align as any, fontWeight: 700, margin: 0 }
      const cls = p.level === 'h1' ? 'text-4xl' : p.level === 'h3' ? 'text-xl' : 'text-3xl'
      const Tag = (p.level || 'h2') as keyof JSX.IntrinsicElements
      return <Tag className={cls} style={style}>{p.text}</Tag>
    }
    case 'text':
      return <p style={{ color: p.color, fontSize: p.size, textAlign: p.align as any, lineHeight: 1.7, margin: 0 }}>{p.text}</p>
    case 'button': {
      const base = 'inline-flex items-center justify-center rounded-xl px-5 py-2.5 text-sm font-medium transition'
      const variant = p.variant === 'secondary' ? 'bg-white/10 text-white hover:bg-white/20'
        : p.variant === 'outline' ? 'border border-white/25 text-white hover:bg-white/10'
        : 'bg-gradient-to-r from-nebula-500/80 to-cyan-glow/70 text-white'
      const cls = `${base} ${variant} ${p.fullWidth ? 'w-full' : ''}`
      return p.href ? <a href={p.href} className={cls}>{p.text}</a> : <span className={cls}>{p.text}</span>
    }
    case 'image':
      return p.src
        ? <img src={p.src} alt={p.alt} style={{ height: p.height, borderRadius: p.radius, objectFit: p.fit, width: '100%' }} />
        : <div className="grid place-items-center rounded-xl border border-dashed border-white/20 bg-white/5 text-xs text-slate-500"
            style={{ height: p.height, borderRadius: p.radius }}>图片占位 · 在右侧填写图片地址</div>
    case 'divider':
      return <hr style={{ border: 0, borderTop: `1px solid ${p.color}`, margin: `${p.spacing}px 0` }} />
    case 'stat':
      return (
        <div className="rounded-2xl border border-white/10 bg-white/5 p-5">
          <div className="text-3xl font-semibold" style={{ color: p.accent }}>{p.value}</div>
          <div className="mt-1 text-xs text-slate-400">{p.label}</div>
        </div>
      )
    case 'linkList': {
      const items = String(p.items || '').split('\n').map((l) => l.trim()).filter(Boolean)
      return (
        <div className="rounded-2xl border border-white/10 bg-white/5 p-5">
          <div className="mb-3 text-sm font-semibold text-white">{p.title}</div>
          <div className="space-y-1">
            {items.map((line, i) => {
              const [label, href] = line.split('|').map((s) => s.trim())
              return <a key={i} href={href || '#'} className="flex items-center justify-between rounded-lg px-2 py-2 text-sm text-slate-300 hover:bg-white/10 hover:text-white">
                <span>{label}</span><span className="text-slate-600">→</span>
              </a>
            })}
          </div>
        </div>
      )
    }
    case 'card':
      return (
        <div style={{ background: p.background, padding: p.padding, borderRadius: p.radius }}>
          <div className="mb-3 text-base font-semibold text-white">{p.title}</div>
          {inner}
        </div>
      )
    case 'container':
      return (
        <div style={{
          display: 'flex', flexDirection: p.direction === 'horizontal' ? 'row' : 'column',
          gap: p.gap, padding: p.padding, background: p.background, borderRadius: 12,
        }}>{inner}</div>
      )
    case 'grid':
      return <div style={{ display: 'grid', gridTemplateColumns: `repeat(${p.columns}, minmax(0,1fr))`, gap: p.gap }}>{inner}</div>
    default:
      return null
  }
}

function NodeView(props: NodeProps) {
  const { node, interactive, selectedId, cb, parentId, index } = props
  const def = REGISTRY[node.type]
  const inner = (
    <>
      {(node.children || []).map((child, i) => (
        <NodeView key={child.id} node={child} interactive={interactive} selectedId={selectedId} cb={cb}
          parentId={node.id} index={i} />
      ))}
      {interactive && def.container && <InnerDropZone parentId={node.id} cb={cb} />}
    </>
  )
  return (
    <NodeShell {...props}>
      {renderControl(node, inner)}
    </NodeShell>
  )
}

/** 设计器画布：可交互渲染。 */
export function DesignCanvas({ nodes, selectedId, cb }: { nodes: DesignNode[]; selectedId: string | null; cb: RendererCallbacks }) {
  const [over, setOver] = useState(false)
  return (
    <div
      className={`min-h-[300px] space-y-3 rounded-2xl p-4 ${over ? 'bg-cyan-glow/5 ring-1 ring-cyan-glow' : ''}`}
      onClick={() => cb.onSelect?.(null)}
      onDragOver={(e) => { e.preventDefault(); setOver(true) }}
      onDragLeave={() => setOver(false)}
      onDrop={(e) => {
        const d = readDrag(e)
        if (!d) return
        e.preventDefault(); e.stopPropagation(); setOver(false)
        if (d.kind === 'new') cb.onDropNew?.(d.value as ControlType, null, 9999)
        else cb.onMove?.(d.value, null, 9999)
      }}
    >
      {nodes.map((node, i) => (
        <NodeView key={node.id} node={node} interactive selectedId={selectedId} cb={cb} parentId={null} index={i} />
      ))}
      {nodes.length === 0 && <p className="py-16 text-center text-sm text-slate-500">从左侧拖一个控件到这里开始设计</p>}
    </div>
  )
}

/** 运行时页面：纯渲染，无交互外壳。 */
export function StaticRenderer({ nodes }: { nodes: DesignNode[] }) {
  return (
    <div className="space-y-4">
      {nodes.map((node) => (
        <NodeView key={node.id} node={node} interactive={false} selectedId={null} parentId={null} index={0} />
      ))}
    </div>
  )
}
