import type { ControlDef, ControlType, PropField } from './types'

const f = (field: PropField) => field

/**
 * 控件注册表：新增控件只需在这里加一条，控件库、属性面板、默认属性自动获得支持。
 * 这是设计器可复用的核心——不为每个控件写一套 UI。
 */
export const REGISTRY: Record<ControlType, ControlDef> = {
  heading: {
    type: 'heading', label: '标题', category: '基础', container: false,
    fields: [
      f({ key: 'text', label: '标题文字', kind: 'text', default: '这是一个标题' }),
      f({ key: 'level', label: '级别', kind: 'select', default: 'h2', options: [
        { label: 'H1 大标题', value: 'h1' }, { label: 'H2 中标题', value: 'h2' }, { label: 'H3 小标题', value: 'h3' },
      ] }),
      f({ key: 'color', label: '文字颜色', kind: 'color', default: '#ffffff' }),
      f({ key: 'align', label: '对齐', kind: 'select', default: 'left', options: [
        { label: '左', value: 'left' }, { label: '中', value: 'center' }, { label: '右', value: 'right' },
      ] }),
    ],
    defaults: { text: '这是一个标题', level: 'h2', color: '#ffffff', align: 'left' },
  },
  text: {
    type: 'text', label: '文本', category: '基础', container: false,
    fields: [
      f({ key: 'text', label: '正文内容', kind: 'textarea', default: '在这里输入一段说明文字。' }),
      f({ key: 'size', label: '字号 (px)', kind: 'number', default: 14, min: 10, max: 48 }),
      f({ key: 'color', label: '文字颜色', kind: 'color', default: '#cbd5e1' }),
      f({ key: 'align', label: '对齐', kind: 'select', default: 'left', options: [
        { label: '左', value: 'left' }, { label: '中', value: 'center' }, { label: '右', value: 'right' },
      ] }),
    ],
    defaults: { text: '在这里输入一段说明文字。', size: 14, color: '#cbd5e1', align: 'left' },
  },
  button: {
    type: 'button', label: '按钮', category: '基础', container: false,
    fields: [
      f({ key: 'text', label: '按钮文字', kind: 'text', default: '点击按钮' }),
      f({ key: 'href', label: '链接地址', kind: 'text', default: '', placeholder: 'https://... 或 /files' }),
      f({ key: 'variant', label: '样式', kind: 'select', default: 'primary', options: [
        { label: '主色', value: 'primary' }, { label: '次要', value: 'secondary' }, { label: '描边', value: 'outline' },
      ] }),
      f({ key: 'fullWidth', label: '占满整行', kind: 'switch', default: false }),
    ],
    defaults: { text: '点击按钮', href: '', variant: 'primary', fullWidth: false },
  },
  image: {
    type: 'image', label: '图片', category: '基础', container: false,
    fields: [
      f({ key: 'src', label: '图片地址', kind: 'text', default: '', placeholder: 'https://... 或 /api/...' }),
      f({ key: 'alt', label: '替代文字', kind: 'text', default: '图片' }),
      f({ key: 'height', label: '高度 (px)', kind: 'number', default: 200, min: 40, max: 900 }),
      f({ key: 'radius', label: '圆角 (px)', kind: 'number', default: 16, min: 0, max: 48 }),
      f({ key: 'fit', label: '填充方式', kind: 'select', default: 'cover', options: [
        { label: '裁剪填满', value: 'cover' }, { label: '完整显示', value: 'contain' },
      ] }),
    ],
    defaults: { src: '', alt: '图片', height: 200, radius: 16, fit: 'cover' },
  },
  divider: {
    type: 'divider', label: '分割线', category: '基础', container: false,
    fields: [
      f({ key: 'color', label: '颜色', kind: 'color', default: 'rgba(255,255,255,0.12)' }),
      f({ key: 'spacing', label: '上下间距 (px)', kind: 'number', default: 16, min: 0, max: 80 }),
    ],
    defaults: { color: 'rgba(255,255,255,0.12)', spacing: 16 },
  },
  stat: {
    type: 'stat', label: '数据卡片', category: '数据', container: false,
    fields: [
      f({ key: 'value', label: '数值', kind: 'text', default: '1,024' }),
      f({ key: 'label', label: '说明', kind: 'text', default: '文件总数' }),
      f({ key: 'accent', label: '强调色', kind: 'color', default: '#22d3ee' }),
    ],
    defaults: { value: '1,024', label: '文件总数', accent: '#22d3ee' },
  },
  linkList: {
    type: 'linkList', label: '链接列表', category: '数据', container: false,
    fields: [
      f({ key: 'title', label: '列表标题', kind: 'text', default: '快捷入口' }),
      f({ key: 'items', label: '条目（每行 名称|地址）', kind: 'textarea', default: '我的文件|/files\n分享链接|/share-list\nAI 助手|/ai' }),
    ],
    defaults: { title: '快捷入口', items: '我的文件|/files\n分享链接|/share-list\nAI 助手|/ai' },
  },
  card: {
    type: 'card', label: '卡片', category: '布局', container: true,
    fields: [
      f({ key: 'title', label: '卡片标题', kind: 'text', default: '卡片标题' }),
      f({ key: 'background', label: '背景色', kind: 'color', default: 'rgba(255,255,255,0.06)' }),
      f({ key: 'padding', label: '内边距 (px)', kind: 'number', default: 20, min: 0, max: 64 }),
      f({ key: 'radius', label: '圆角 (px)', kind: 'number', default: 16, min: 0, max: 48 }),
    ],
    defaults: { title: '卡片标题', background: 'rgba(255,255,255,0.06)', padding: 20, radius: 16 },
  },
  container: {
    type: 'container', label: '容器', category: '布局', container: true,
    fields: [
      f({ key: 'gap', label: '子元素间距 (px)', kind: 'number', default: 12, min: 0, max: 64 }),
      f({ key: 'direction', label: '排列方向', kind: 'select', default: 'vertical', options: [
        { label: '纵向', value: 'vertical' }, { label: '横向', value: 'horizontal' },
      ] }),
      f({ key: 'padding', label: '内边距 (px)', kind: 'number', default: 16, min: 0, max: 64 }),
      f({ key: 'background', label: '背景色', kind: 'color', default: 'rgba(255,255,255,0.03)' }),
    ],
    defaults: { gap: 12, direction: 'vertical', padding: 16, background: 'rgba(255,255,255,0.03)' },
  },
  grid: {
    type: 'grid', label: '网格', category: '布局', container: true,
    fields: [
      f({ key: 'columns', label: '列数', kind: 'number', default: 3, min: 1, max: 6 }),
      f({ key: 'gap', label: '间距 (px)', kind: 'number', default: 12, min: 0, max: 48 }),
    ],
    defaults: { columns: 3, gap: 12 },
  },
}

export const CONTROL_LIST = Object.values(REGISTRY)

export const CATEGORIES = ['基础', '布局', '数据'] as const

export function labelOf(type: ControlType): string {
  return REGISTRY[type]?.label ?? type
}
