import { Suspense, lazy } from 'react'
import type { EChartsOption } from 'echarts'
import { Loader2 } from 'lucide-react'

// echarts-for-react 会把整个 echarts 拖进 chunk（~1MB）。
// 管理首页的图表区域不需要首屏即可用，因此二级懒加载：
// 只有真正渲染到图表时才下载 echarts，Dashboard 主 chunk 因此大幅瘦身。
const ReactECharts = lazy(() => import('echarts-for-react'))

interface LazyChartProps {
  option: EChartsOption
  height?: number | string
  minWidth?: number | string
  className?: string
}

export default function LazyChart({ option, height = 280, minWidth, className }: LazyChartProps) {
  return (
    <Suspense fallback={
      <div className="grid h-40 place-items-center" style={{ minHeight: typeof height === 'number' ? height : 200 }}>
        <Loader2 className="h-5 w-5 animate-spin text-nebula-300" />
      </div>
    }>
      <div className={className ?? ''}>
        <ReactECharts option={option} notMerge style={{ height, minWidth }} />
      </div>
    </Suspense>
  )
}
