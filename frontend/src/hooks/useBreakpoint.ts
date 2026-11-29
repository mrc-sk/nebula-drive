import { useEffect, useState } from 'react'

/**
 * 响应式断点（与 tailwind.config.ts 的 screens 保持一致）。
 * xs 用于窄屏手机，5xl 用于超宽/4K 屏。
 */
export const BREAKPOINTS = {
  xs: 400,
  sm: 640,
  md: 768,
  lg: 1024,
  xl: 1280,
  '2xl': 1536,
  '3xl': 1920,
  '4xl': 2560,
  '5xl': 3440,
} as const

export type Breakpoint = keyof typeof BREAKPOINTS

export interface BreakpointInfo {
  width: number
  height: number
  bp: Breakpoint
  isMobile: boolean
  isTablet: boolean
  isDesktop: boolean
  isWide: boolean
  isUltraWide: boolean
  /** 触摸设备（无精细指针） */
  isTouch: boolean
  /** 系统缩放/高 DPI 近似：宽度小但 DPR 高 */
  dpr: number
}

function measure(): BreakpointInfo {
  const w = typeof window === 'undefined' ? 1280 : window.innerWidth
  const h = typeof window === 'undefined' ? 800 : window.innerHeight
  let bp: Breakpoint = 'xs'
  for (const [k, v] of Object.entries(BREAKPOINTS)) {
    if (w >= v) bp = k as Breakpoint
  }
  return {
    width: w,
    height: h,
    bp,
    isMobile: w < BREAKPOINTS.md,
    isTablet: w >= BREAKPOINTS.md && w < BREAKPOINTS.lg,
    isDesktop: w >= BREAKPOINTS.lg,
    isWide: w >= BREAKPOINTS['3xl'],
    isUltraWide: w >= BREAKPOINTS['4xl'],
    isTouch: typeof window !== 'undefined' && window.matchMedia?.('(pointer: coarse)').matches,
    dpr: typeof window === 'undefined' ? 1 : window.devicePixelRatio || 1,
  }
}

/**
 * 订阅窗口尺寸并返回断点信息。resize 做了 80ms 防抖，避免拖拽窗口时疯狂重渲染。
 */
export function useBreakpoint(): BreakpointInfo {
  const [info, setInfo] = useState<BreakpointInfo>(measure)

  useEffect(() => {
    let timer: number | undefined
    const onResize = () => {
      window.clearTimeout(timer)
      timer = window.setTimeout(() => setInfo(measure()), 80)
    }
    window.addEventListener('resize', onResize)
    window.addEventListener('orientationchange', onResize)
    return () => {
      window.clearTimeout(timer)
      window.removeEventListener('resize', onResize)
      window.removeEventListener('orientationchange', onResize)
    }
  }, [])

  return info
}

/**
 * 仅判断「是否达到某断点」，用于简单分支。
 */
export function useMinWidth(bp: Breakpoint): boolean {
  const { width } = useBreakpoint()
  return width >= BREAKPOINTS[bp]
}
