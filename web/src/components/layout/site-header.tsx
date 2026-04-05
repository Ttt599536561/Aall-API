import { Link } from 'react-router-dom'

import { buttonVariants } from '@/components/ui/button-variants'
import { cn } from '@/lib/utils'

const links = [
  { label: '能力模块', href: '#capabilities' },
  { label: '架构骨架', href: '#architecture' },
  { label: '部署方式', href: '#deployment' },
]

export function SiteHeader() {
  return (
    <header className="sticky top-0 z-30 border-b border-white/30 bg-background/80 backdrop-blur-xl">
      <div className="mx-auto flex max-w-7xl items-center justify-between gap-4 px-6 py-4 lg:px-8">
        <Link className="flex items-center gap-3" to="/">
          <span className="inline-flex size-11 items-center justify-center rounded-2xl bg-accent text-sm font-bold uppercase text-accent-foreground shadow-glow">
            A
          </span>
          <div>
            <p className="font-display text-lg font-semibold">Aall API</p>
            <p className="text-xs uppercase tracking-[0.24em] text-muted-foreground">
              Unified AI gateway
            </p>
          </div>
        </Link>

        <nav className="hidden items-center gap-6 text-sm text-muted-foreground lg:flex">
          {links.map((item) => (
            <a className="transition-colors hover:text-foreground" href={item.href} key={item.href}>
              {item.label}
            </a>
          ))}
        </nav>

        <div className="flex items-center gap-3">
          <Link
            className={cn(buttonVariants({ variant: 'ghost', size: 'sm' }), 'hidden sm:inline-flex')}
            to="/dashboard"
          >
            后台预览
          </Link>
          <a className={cn(buttonVariants({ variant: 'secondary', size: 'sm' }))} href="#hero">
            查看骨架
          </a>
        </div>
      </div>
    </header>
  )
}
