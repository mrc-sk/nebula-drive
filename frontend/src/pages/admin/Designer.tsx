import { useRef, useState } from 'react'
import {
  Boxes, LayoutTemplate, SlidersHorizontal, Undo2, Redo2, Eye, Pencil,
  Plus, Trash2, Copy, Download, Upload, FileCode2, ChevronDown, GripVertical,
  Type, AlignLeft, MousePointerClick, Image as ImageIcon, Minus, BarChart3,
  LayoutGrid, Rows3, Grid3X3, Link2,
} from 'lucide-react'
import { useDesigner } from '../../designer/store'
import { CATEGORIES, CONTROL_LIST, REGISTRY } from '../../designer/registry'
import { DesignCanvas, StaticRenderer } from '../../designer/Renderer'
import { generateJSON, generateTSX } from '../../designer/exporter'
import type { ControlType, PropField } from '../../designer/types'

const ICONS: Record<ControlType, any> = {
  heading: Type, text: AlignLeft, button: MousePointerClick, image: ImageIcon,
  divider: Minus, stat: BarChart3, card: LayoutTemplate, container: Rows3,
  grid: Grid3X3, linkList: Link2,
}

function download(name: string, content: string, mime = 'text/plain;charset=utf-8') {
  const blob = new Blob([content], { type: mime })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = name
  a.click()
  URL.revokeObjectURL(url)
}

export default function Designer() {
  const s = useDesigner()
  const page = s.current()
  const selected = s.selectedId ? s.findNode(s.selectedId) : null
  const fileRef = useRef<HTMLInputElement>(null)
  const [showPages, setShowPages] = useState(false)

  const cb = {
    onSelect: s.select,
    onDropNew: (t: ControlType, parent: string | null, index: number) => s.addNode(t, parent, index),
    onMove: (id: string, parent: string | null, index: number) => s.moveNode(id, parent, index),
  }

  const exportTSX = () => {
    download(`${page.name || 'page'}.tsx`, generateTSX(page))
  }
  const exportJSON = () => {
    download('nebula-designer.json', generateJSON(s.pages), 'application/json')
  }
  const importJSON = (file: File) => {
    const reader = new FileReader()
    reader.onload = () => {
      try { s.importPages(JSON.parse(String(reader.result))) } catch { /* 坏文件忽略 */ }
    }
    reader.readAsText(file)
  }

  return (
    <div className="space-y-4 p-1">
      {/* 工具栏 */}
      <div className="glass flex flex-wrap items-center gap-2 rounded-2xl p-3">
        <div className="grid h-9 w-9 place-items-center rounded-xl bg-gradient-to-br from-nebula-500/40 to-cyan-glow/30">
          <LayoutTemplate className="h-4 w-4 text-cyan-glow" />
        </div>
        <div>
          <h1 className="text-base font-semibold text-white">可视化设计器</h1>
          <p className="text-[10px] text-slate-500">拖控件 → 改属性 → 导出 TSX 进正式版</p>
        </div>

        <div className="ml-2 flex items-center gap-1.5 border-l border-white/10 pl-3">
          <div className="relative">
            <button type="button" onClick={() => setShowPages((v) => !v)}
              className="btn-ghost flex h-9 items-center gap-1.5 px-3 text-xs">
              {page.name}<ChevronDown className="h-3 w-3" />
            </button>
            {showPages && (
              <div className="glass-strong absolute left-0 top-11 z-30 w-64 rounded-xl p-2 shadow-glass-lg">
                {s.pages.map((p) => (
                  <div key={p.id} className="flex items-center gap-1 rounded-lg hover:bg-white/10">
                    <button type="button" className="flex-1 truncate px-2 py-2 text-left text-xs text-slate-200"
                      onClick={() => { s.switchPage(p.id); setShowPages(false) }}>
                      {p.name} <span className="text-slate-500">/p/{p.slug}</span>
                    </button>
                    {s.pages.length > 1 && (
                      <button type="button" className="p-1.5 text-slate-500 hover:text-rose-300"
                        onClick={() => s.removePage(p.id)}><Trash2 className="h-3.5 w-3.5" /></button>
                    )}
                  </div>
                ))}
                <button type="button" onClick={() => { s.addPage(); setShowPages(false) }}
                  className="mt-1 flex w-full items-center gap-1.5 rounded-lg bg-white/5 px-2 py-2 text-xs text-cyan-300">
                  <Plus className="h-3.5 w-3.5" />新建页面
                </button>
              </div>
            )}
          </div>
        </div>

        <div className="ml-auto flex flex-wrap items-center gap-1.5">
          <button type="button" className="btn-ghost grid h-9 w-9 place-items-center" title="撤销"
            disabled={!s.past.length} onClick={s.undo}><Undo2 className="h-4 w-4" /></button>
          <button type="button" className="btn-ghost grid h-9 w-9 place-items-center" title="重做"
            disabled={!s.future.length} onClick={s.redo}><Redo2 className="h-4 w-4" /></button>
          <button type="button" className={`btn-ghost flex h-9 items-center gap-1.5 px-3 text-xs ${s.preview ? 'text-cyan-300' : ''}`}
            onClick={() => s.setPreview(!s.preview)}>
            {s.preview ? <Pencil className="h-3.5 w-3.5" /> : <Eye className="h-3.5 w-3.5" />}
            {s.preview ? '返回编辑' : '预览'}
          </button>
          <button type="button" className="btn-ghost grid h-9 w-9 place-items-center" title="导入 JSON"
            onClick={() => fileRef.current?.click()}><Upload className="h-4 w-4" /></button>
          <input ref={fileRef} type="file" accept="application/json" className="hidden"
            onChange={(e) => { const f = e.target.files?.[0]; if (f) importJSON(f); e.target.value = '' }} />
          <button type="button" className="btn-ghost flex h-9 items-center gap-1.5 px-3 text-xs"
            onClick={exportJSON}><Download className="h-3.5 w-3.5" />JSON</button>
          <button type="button" onClick={exportTSX}
            className="flex h-9 items-center gap-1.5 rounded-xl bg-gradient-to-r from-nebula-500/80 to-cyan-glow/70 px-4 text-xs font-medium text-white">
            <FileCode2 className="h-3.5 w-3.5" />导出 TSX
          </button>
        </div>
      </div>

      {s.preview ? (
        <div className="glass rounded-2xl p-6">
          <div className="mx-auto max-w-5xl">
            <h2 className="mb-1 text-2xl font-semibold text-white">{page.name}</h2>
            <p className="mb-6 text-sm text-slate-400">{page.description}</p>
            <StaticRenderer nodes={page.nodes} />
          </div>
        </div>
      ) : (
        <div className="grid gap-3 lg:grid-cols-[190px_1fr_250px]">
          {/* 左：控件库 */}
          <aside className="glass rounded-2xl p-3">
            <div className="mb-3 flex items-center gap-1.5 text-xs font-semibold text-white">
              <Boxes className="h-3.5 w-3.5 text-cyan-glow" />控件库
            </div>
            {CATEGORIES.map((cat) => (
              <div key={cat} className="mb-3">
                <div className="mb-1.5 px-1 text-[10px] uppercase tracking-wider text-slate-500">{cat}</div>
                <div className="space-y-1.5">
                  {CONTROL_LIST.filter((c) => c.category === cat).map((c) => {
                    const Icon = ICONS[c.type] || GripVertical
                    return (
                      <div key={c.type} draggable
                        onDragStart={(e) => {
                          e.dataTransfer.setData('designer/kind', 'new')
                          e.dataTransfer.setData('designer/value', c.type)
                          e.dataTransfer.effectAllowed = 'copy'
                        }}
                        className="flex cursor-grab items-center gap-2 rounded-lg border border-white/10 bg-white/5 px-2.5 py-2 text-xs text-slate-200 transition hover:border-cyan-glow/50 hover:bg-white/10 active:cursor-grabbing">
                        <Icon className="h-3.5 w-3.5 text-cyan-300" />{c.label}
                        <GripVertical className="ml-auto h-3 w-3 text-slate-600" />
                      </div>
                    )
                  })}
                </div>
              </div>
            ))}
            <p className="mt-2 rounded-lg bg-white/5 p-2 text-[10px] leading-relaxed text-slate-500">
              拖动控件到中间画布。容器类控件可继续往内部拖入子控件。
            </p>
          </aside>

          {/* 中：画布 */}
          <section className="glass min-w-0 rounded-2xl p-4">
            <div className="mb-3 flex items-center gap-2 border-b border-white/10 pb-3">
              <span className="text-xs font-medium text-white">画布</span>
              <input value={page.name} onChange={(e) => s.patchPage({ name: e.target.value })}
                className="glass-input h-8 flex-1 text-xs" placeholder="页面名称" />
              <span className="text-[10px] text-slate-500">/p/</span>
              <input value={page.slug} onChange={(e) => s.patchPage({ slug: e.target.value.replace(/[^a-z0-9-]/g, '') })}
                className="glass-input h-8 w-24 text-xs" placeholder="slug" />
            </div>
            <div className="rounded-2xl border border-white/10 bg-black/20 p-4">
              <DesignCanvas nodes={page.nodes} selectedId={s.selectedId} cb={cb} />
            </div>
            <p className="mt-3 text-[10px] text-slate-500">
              提示：点选控件后可拖动排序；选中后按右侧「复制 / 删除」。所有改动自动保存在本机浏览器。
            </p>
          </section>

          {/* 右：属性面板 */}
          <aside className="glass rounded-2xl p-3">
            <div className="mb-3 flex items-center gap-1.5 text-xs font-semibold text-white">
              <SlidersHorizontal className="h-3.5 w-3.5 text-cyan-glow" />属性
            </div>
            {!selected ? (
              <p className="py-10 text-center text-[11px] leading-relaxed text-slate-500">
                在画布中点选一个控件<br />即可在此编辑它的属性
              </p>
            ) : (
              <>
                <div className="mb-3 flex items-center justify-between rounded-lg bg-white/5 px-2 py-2">
                  <span className="text-xs font-medium text-cyan-200">{REGISTRY[selected.type].label}</span>
                  <div className="flex gap-1">
                    <button type="button" title="复制" onClick={() => s.duplicateNode(selected.id)}
                      className="p-1 text-slate-400 hover:text-white"><Copy className="h-3.5 w-3.5" /></button>
                    <button type="button" title="删除" onClick={() => s.removeNode(selected.id)}
                      className="p-1 text-slate-400 hover:text-rose-300"><Trash2 className="h-3.5 w-3.5" /></button>
                  </div>
                </div>
                <div className="space-y-3">
                  {REGISTRY[selected.type].fields.map((f) => (
                    <PropInput key={f.key} field={f}
                      value={selected.props[f.key]}
                      onChange={(v) => s.patchNode(selected.id, { [f.key]: v })} />
                  ))}
                </div>
              </>
            )}
          </aside>
        </div>
      )}
    </div>
  )
}

function PropInput({ field, value, onChange }: { field: PropField; value: any; onChange: (v: any) => void }) {
  const common = 'glass-input w-full text-xs'
  const v = value ?? field.default
  return (
    <div>
      <div className="mb-1 text-[10px] text-slate-400">{field.label}</div>
      {field.kind === 'text' && (
        <input className={common} value={String(v)} placeholder={field.placeholder} onChange={(e) => onChange(e.target.value)} />
      )}
      {field.kind === 'textarea' && (
        <textarea className={`${common} min-h-[72px] resize-y`} value={String(v)} placeholder={field.placeholder}
          onChange={(e) => onChange(e.target.value)} />
      )}
      {field.kind === 'number' && (
        <input type="number" className={common} value={Number(v)} min={field.min} max={field.max}
          onChange={(e) => onChange(Number(e.target.value))} />
      )}
      {field.kind === 'color' && (
        <div className="flex items-center gap-2">
          <input type="color" value={String(v).startsWith('#') ? String(v) : '#ffffff'}
            onChange={(e) => onChange(e.target.value)} className="h-8 w-10 cursor-pointer rounded border border-white/20 bg-transparent" />
          <input className={common} value={String(v)} onChange={(e) => onChange(e.target.value)} />
        </div>
      )}
      {field.kind === 'select' && (
        <select className={common} value={String(v)} onChange={(e) => onChange(e.target.value)}>
          {field.options.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
        </select>
      )}
      {field.kind === 'switch' && (
        <button type="button" onClick={() => onChange(!v)}
          className={`flex h-7 w-12 items-center rounded-full px-1 transition ${v ? 'bg-cyan-glow/70' : 'bg-white/15'}`}>
          <span className={`h-5 w-5 rounded-full bg-white transition ${v ? 'translate-x-5' : ''}`} />
        </button>
      )}
    </div>
  )
}
