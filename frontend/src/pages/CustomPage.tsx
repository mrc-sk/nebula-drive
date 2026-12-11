import { useParams } from 'react-router-dom'
import { FileQuestion } from 'lucide-react'
import MainLayout from '../layouts/MainLayout'
import { StaticRenderer } from '../designer/Renderer'
import type { DesignPage } from '../designer/types'

function loadPages(): DesignPage[] {
  try {
    const raw = localStorage.getItem('nebula.designer.v1')
    const parsed = raw ? JSON.parse(raw) : []
    return Array.isArray(parsed) ? parsed : []
  } catch { return [] }
}

/**
 * 设计页面的运行时容器：读取设计器保存在本机的页面配置并渲染。
 * 同一浏览器 /p/<slug> 可直接访问；要跨设备发布，用设计器的「导出 TSX」
 * 把页面源码纳入正式版构建。
 */
export default function CustomPage() {
  const { slug } = useParams<{ slug: string }>()
  const page = loadPages().find((p) => p.slug === slug)

  return (
    <MainLayout>
      <div className="mx-auto max-w-5xl space-y-4 p-4 md:p-8">
        {!page ? (
          <div className="glass grid place-items-center rounded-2xl py-20 text-center">
            <div>
              <FileQuestion className="mx-auto h-10 w-10 text-slate-600" />
              <h2 className="mt-4 text-lg font-semibold text-white">页面不存在</h2>
              <p className="mt-1 text-sm text-slate-400">没有找到 /p/{slug}，请检查 slug 或用设计器重新发布。</p>
            </div>
          </div>
        ) : (
          <>
            <div>
              <h1 className="text-2xl font-semibold text-white">{page.name}</h1>
              {page.description && <p className="mt-1 text-sm text-slate-400">{page.description}</p>}
            </div>
            <StaticRenderer nodes={page.nodes} />
          </>
        )}
      </div>
    </MainLayout>
  )
}
