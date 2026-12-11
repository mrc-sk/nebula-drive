// 可视化设计器的核心数据模型。
// 设计产物是一棵 DesignNode 树，可被 Renderer 直接渲染，也可导出成 TSX 源码。

export type ControlType =
  | 'heading'
  | 'text'
  | 'button'
  | 'image'
  | 'divider'
  | 'stat'
  | 'card'
  | 'container'
  | 'grid'
  | 'linkList'

/** 画布中的一个节点。props 的形状由控件注册表定义。 */
export interface DesignNode {
  id: string
  type: ControlType
  props: Record<string, any>
  children?: DesignNode[]
}

/** 一个可设计页面。slug 决定运行时访问路径 /p/<slug>。 */
export interface DesignPage {
  id: string
  name: string
  slug: string
  description: string
  nodes: DesignNode[]
  updatedAt: number
}

/** 属性面板字段定义——注册表用它自动生成编辑表单。 */
export type PropField =
  | { key: string; label: string; kind: 'text'; default: string; placeholder?: string }
  | { key: string; label: string; kind: 'textarea'; default: string; placeholder?: string }
  | { key: string; label: string; kind: 'number'; default: number; min?: number; max?: number }
  | { key: string; label: string; kind: 'color'; default: string }
  | { key: string; label: string; kind: 'select'; default: string; options: Array<{ label: string; value: string }> }
  | { key: string; label: string; kind: 'switch'; default: boolean }

/** 控件定义。渲染函数保持纯函数，以便同时用于画布与导出代码的心智模型。 */
export interface ControlDef {
  type: ControlType
  label: string
  category: '基础' | '布局' | '数据'
  /** 是否可容纳子节点 */
  container: boolean
  fields: PropField[]
  defaults: Record<string, any>
}

export function newId(): string {
  return 'n_' + Math.random().toString(36).slice(2, 9)
}

export function makeNode(type: ControlType, def: ControlDef): DesignNode {
  return { id: newId(), type, props: { ...def.defaults }, children: def.container ? [] : undefined }
}
