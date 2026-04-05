import { Activity, Gauge, KeyRound, Layers3, ShieldCheck } from 'lucide-react'
import { Link } from 'react-router-dom'

import { Badge } from '@/components/ui/badge'
import { cn } from '@/lib/utils'

const items = [
  { icon: Gauge, label: '概览', href: '/dashboard', featured: true },
  { icon: KeyRound, label: '令牌', href: '/dashboard#tokens', featured: false },
  { icon: Layers3, label: '渠道', href: '/dashboard#channels', featured: false },
  { icon: Activity, label: '兑换码', href: '/dashboard#redeem', featured: false },
]

export function DashboardSidebar() {
  return (
    <aside className="mesh-panel hidden w-72 shrink-0 rounded-[32px] p-6 lg:block">
      <div className="space-y-6">
        <div className="space-y-3">
          <Badge variant="primary">Admin Surface</Badge>
          <div>
            <p className="font-display text-2xl font-semibold">Aall 控制台</p>
            <p className="mt-2 text-sm leading-6 text-muted-foreground">
              为认证、渠道、配额、兑换码和协议中转预留了明确的扩展边界。
            </p>
          </div>
        </div>

        <div className="space-y-2">
          {items.map((item) => {
            const Icon = item.icon
            return (
              <Link
                className={cn(
                  'flex items-center gap-3 rounded-2xl px-4 py-3 text-sm font-medium transition-all',
                  item.featured
                    ? 'bg-accent text-accent-foreground shadow-glow'
                    : 'text-muted-foreground hover:bg-white/80 hover:text-foreground',
                )}
                key={item.href}
                to={item.href}
              >
                <Icon className="size-4" />
                {item.label}
              </Link>
            )
          })}
        </div>

        <div className="rounded-[28px] bg-accent p-5 text-accent-foreground">
          <div className="flex items-center gap-3">
            <ShieldCheck className="size-5" />
            <p className="font-display text-lg font-semibold">安全默认开启</p>
          </div>
          <p className="mt-3 text-sm leading-6 text-accent-foreground/80">
            JWT、API Key 哈希存储、请求 ID 和核心路径限流都已经有落点。
          </p>
        </div>
      </div>
    </aside>
  )
}
