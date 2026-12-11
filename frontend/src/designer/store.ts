import { create } from 'zustand'
import { REGISTRY } from './registry'
import { makeNode, newId, type ControlType, type DesignNode, type DesignPage } from './types'

const STORAGE_KEY = 'nebula.designer.v1'

function clone<T>(v: T): T {
  return JSON.parse(JSON.stringify(v))
}

function samplePage(): DesignPage {
  return {
    id: newId(),
    name: '我的第一个页面',
    slug: 'welcome',
    description: '用可视化设计器创建的页面',
    updatedAt: Date.now(),
    nodes: [
      makeNode('heading', REGISTRY.heading) as DesignNode,
      makeNode('text', REGISTRY.text) as DesignNode,
      makeNode('divider', REGISTRY.divider) as DesignNode,
    ],
  }
}

function loadPages(): DesignPage[] {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) return [samplePage()]
    const parsed = JSON.parse(raw)
    if (!Array.isArray(parsed) || parsed.length === 0) return [samplePage()]
    return parsed
  } catch {
    return [samplePage()]
  }
}

interface DesignerState {
  pages: DesignPage[]
  currentId: string
  selectedId: string | null
  preview: boolean
  past: DesignPage[][]
  future: DesignPage[][]

  current: () => DesignPage
  select: (id: string | null) => void
  setPreview: (v: boolean) => void

  addPage: () => void
  switchPage: (id: string) => void
  removePage: (id: string) => void
  patchPage: (patch: Partial<Pick<DesignPage, 'name' | 'slug' | 'description'>>) => void

  addNode: (type: ControlType, parentId?: string | null, index?: number) => void
  moveNode: (id: string, parentId: string | null, index: number) => void
  removeNode: (id: string) => void
  patchNode: (id: string, patch: Record<string, any>) => void
  duplicateNode: (id: string) => void

  undo: () => void
  redo: () => void
  importPages: (pages: DesignPage[]) => void
  findNode: (id: string) => DesignNode | null
}

/** 在树中定位节点及其父列表，返回可修改的引用。 */
function locate(nodes: DesignNode[], id: string): { node: DesignNode; list: DesignNode[]; index: number } | null {
  for (let i = 0; i < nodes.length; i++) {
    if (nodes[i].id === id) return { node: nodes[i], list: nodes, index: i }
    if (nodes[i].children) {
      const found = locate(nodes[i].children!, id)
      if (found) return found
    }
  }
  return null
}

function detach(nodes: DesignNode[], id: string): DesignNode | null {
  const hit = locate(nodes, id)
  if (!hit) return null
  return hit.list.splice(hit.index, 1)[0]
}

function persist(pages: DesignPage[]) {
  try { localStorage.setItem(STORAGE_KEY, JSON.stringify(pages)) } catch { /* 配额满时静默 */ }
}

const initialPages = loadPages()
// 首次打开就把示例页面落盘，保证「打开即存在」；否则未做任何操作就关掉时
// localStorage 仍为空，外部读取（如 /p/<slug> 运行时页）会误判页面不存在。
if (typeof window !== 'undefined' && !localStorage.getItem(STORAGE_KEY)) persist(initialPages)

export const useDesigner = create<DesignerState>((set, get) => {
  /** 提交一次可撤销的变更：push 快照 → 应用变换 → 持久化 → 清 future */
  const commit = (fn: (pages: DesignPage[]) => void) => {
    const { pages, currentId, past } = get()
    const next = clone(pages)
    fn(next)
    const idx = next.findIndex((p) => p.id === currentId)
    if (idx >= 0) next[idx].updatedAt = Date.now()
    persist(next)
    set({ pages: next, past: [...past.slice(-49), pages], future: [] })
  }

  return {
    pages: initialPages,
    currentId: initialPages[0].id,
    selectedId: null,
    preview: false,
    past: [],
    future: [],

    current: () => {
      const s = get()
      return s.pages.find((p) => p.id === s.currentId) ?? s.pages[0]
    },
    select: (id) => set({ selectedId: id }),
    setPreview: (v) => set({ preview: v, selectedId: v ? null : get().selectedId }),

    addPage: () => {
      const p: DesignPage = {
        id: newId(), name: '未命名页面', slug: 'page-' + Math.random().toString(36).slice(2, 6),
        description: '', nodes: [], updatedAt: Date.now(),
      }
      const next = [...get().pages, p]
      persist(next)
      set({ pages: next, currentId: p.id, selectedId: null, past: [...get().past.slice(-49), get().pages], future: [] })
    },
    switchPage: (id) => set({ currentId: id, selectedId: null }),
    removePage: (id) => {
      if (get().pages.length <= 1) return
      const next = get().pages.filter((p) => p.id !== id)
      persist(next)
      set({
        pages: next,
        currentId: get().currentId === id ? next[0].id : get().currentId,
        selectedId: null,
        past: [...get().past.slice(-49), get().pages], future: [],
      })
    },
    patchPage: (patch) => commit((pages) => {
      const p = pages.find((x) => x.id === get().currentId)
      if (p) Object.assign(p, patch)
    }),

    addNode: (type, parentId = null, index) => commit((pages) => {
      const page = pages.find((p) => p.id === get().currentId)
      if (!page) return
      const node = makeNode(type, REGISTRY[type])
      const list = parentId ? locate(page.nodes, parentId)?.node.children : page.nodes
      if (!list) return
      const at = index === undefined ? list.length : Math.max(0, Math.min(index, list.length))
      list.splice(at, 0, node)
      set({ selectedId: node.id })
    }),

    moveNode: (id, parentId, index) => commit((pages) => {
      const page = pages.find((p) => p.id === get().currentId)
      if (!page || id === parentId) return
      const node = detach(page.nodes, id)
      if (!node) return
      const list = parentId ? locate(page.nodes, parentId)?.node.children : page.nodes
      if (!list) { page.nodes.push(node); return }
      list.splice(Math.max(0, Math.min(index, list.length)), 0, node)
      set({ selectedId: id })
    }),

    removeNode: (id) => commit((pages) => {
      const page = pages.find((p) => p.id === get().currentId)
      if (!page) return
      detach(page.nodes, id)
      if (get().selectedId === id) set({ selectedId: null })
    }),

    patchNode: (id, patch) => commit((pages) => {
      const page = pages.find((p) => p.id === get().currentId)
      const hit = page ? locate(page.nodes, id) : null
      if (hit) hit.node.props = { ...hit.node.props, ...patch }
    }),

    duplicateNode: (id) => commit((pages) => {
      const page = pages.find((p) => p.id === get().currentId)
      const hit = page ? locate(page.nodes, id) : null
      if (!hit) return
      const copy = clone(hit.node)
      const reId = (n: DesignNode) => { n.id = newId(); n.children?.forEach(reId) }
      reId(copy)
      hit.list.splice(hit.index + 1, 0, copy)
      set({ selectedId: copy.id })
    }),

    undo: () => {
      const { past, future, pages } = get()
      if (!past.length) return
      const prev = past[past.length - 1]
      persist(prev)
      set({ pages: prev, past: past.slice(0, -1), future: [pages, ...future].slice(0, 50), selectedId: null })
    },
    redo: () => {
      const { past, future, pages } = get()
      if (!future.length) return
      const next = future[0]
      persist(next)
      set({ pages: next, past: [...past.slice(-49), pages], future: future.slice(1), selectedId: null })
    },
    importPages: (pages) => {
      if (!Array.isArray(pages) || !pages.length) return
      persist(pages)
      set({ pages, currentId: pages[0].id, selectedId: null, past: [...get().past.slice(-49), get().pages], future: [] })
    },
    findNode: (id) => {
      const page = get().current()
      return locate(page.nodes, id)?.node ?? null
    },
  }
})
