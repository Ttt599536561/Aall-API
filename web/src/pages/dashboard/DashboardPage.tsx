import {
  Activity,
  ArrowUpRight,
  ChartColumn,
  Coins,
  KeyRound,
  Layers3,
  ShieldCheck,
  Users,
} from 'lucide-react'
import { Link } from 'react-router-dom'

import { DashboardSidebar } from '@/components/layout/dashboard-sidebar'
import { Badge } from '@/components/ui/badge'
import { buttonVariants } from '@/components/ui/button-variants'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { cn } from '@/lib/utils'

const metrics = [
  { icon: Users, label: '用户总量', value: '248', change: '+12% this week' },
  { icon: KeyRound, label: '活跃 API Key', value: '61', change: '4 keys expiring soon' },
  { icon: Layers3, label: '健康渠道', value: '6', change: '1 paused for maintenance' },
  { icon: Coins, label: '今日额度消耗', value: '128k', change: 'Real-time quota ledger ready' },
]

const requestTrend = [
  { label: 'Mon', value: 52 },
  { label: 'Tue', value: 68 },
  { label: 'Wed', value: 84 },
  { label: 'Thu', value: 77 },
  { label: 'Fri', value: 92 },
  { label: 'Sat', value: 58 },
]

const tokenRows = [
  { name: 'Frontend Playground', prefix: 'sk_aall_51ae...', quota: '200k', status: 'active' },
  { name: 'Team Shared Bot', prefix: 'sk_aall_a8c2...', quota: '1.2M', status: 'active' },
  { name: 'Gemini Adapter Test', prefix: 'sk_aall_f942...', quota: '120k', status: 'expiring' },
]

const channelRows = [
  { name: 'OpenAI Primary', provider: 'OpenAI', weight: 10, status: 'healthy' },
  { name: 'Claude Fallback', provider: 'Anthropic', weight: 5, status: 'healthy' },
  { name: 'Gemini Burst', provider: 'Google', weight: 3, status: 'paused' },
]

const actions = [
  {
    title: 'Auth & Profile',
    endpoint: '/api/v1/auth/register · /login · /me',
    text: '注册、登录、当前用户获取都已经铺好路由和 JWT 中间件。',
  },
  {
    title: 'Tokens & Quota',
    endpoint: '/api/v1/tokens · /api/v1/admin/quota/adjust',
    text: '支持用户自建令牌，也给管理员保留了额度调整入口。',
  },
  {
    title: 'Relay Surface',
    endpoint: '/v1/chat/completions',
    text: '入口已按 OpenAI 兼容格式返回，占位 adapter 可以直接替换成真实 provider。',
  },
]

export function DashboardPage() {
  return (
    <div className="min-h-screen px-4 py-4 md:px-6 lg:px-8">
      <div className="mx-auto flex max-w-7xl gap-6">
        <DashboardSidebar />

        <main className="flex-1 space-y-6">
          <Card className="rounded-[32px] px-6 py-6">
            <div className="flex flex-col gap-6 lg:flex-row lg:items-center lg:justify-between">
              <div className="space-y-3">
                <Badge variant="success">Dashboard Skeleton</Badge>
                <div>
                  <h1 className="font-display text-3xl font-semibold md:text-4xl">
                    控制台已经有可扩展的视觉和模块承载面
                  </h1>
                  <p className="mt-3 max-w-3xl text-sm leading-7 text-muted-foreground">
                    当前页面使用 mock 数据展示未来的后台结构。接线时优先绑定
                    `/api/v1/dashboard/overview`、`/api/v1/admin/users`、
                    `/api/v1/admin/channels` 和 `/api/v1/tokens` 即可。
                  </p>
                </div>
              </div>

              <div className="flex flex-col gap-3 sm:flex-row">
                <Link
                  className={cn(buttonVariants({ variant: 'ghost', size: 'default' }))}
                  to="/"
                >
                  返回 Landing
                </Link>
                <a
                  className={cn(buttonVariants({ variant: 'secondary', size: 'default' }))}
                  href="#actions"
                >
                  查看接口映射
                </a>
              </div>
            </div>
          </Card>

          <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
            {metrics.map((item) => {
              const Icon = item.icon
              return (
                <Card className="rounded-[28px]" key={item.label}>
                  <CardContent className="p-6">
                    <div className="flex items-center justify-between">
                      <div className="flex size-11 items-center justify-center rounded-2xl bg-accent text-accent-foreground">
                        <Icon className="size-5" />
                      </div>
                      <ArrowUpRight className="size-4 text-muted-foreground" />
                    </div>
                    <p className="mt-6 text-sm text-muted-foreground">{item.label}</p>
                    <p className="mt-2 font-display text-4xl font-semibold">{item.value}</p>
                    <p className="mt-3 text-sm text-muted-foreground">{item.change}</p>
                  </CardContent>
                </Card>
              )
            })}
          </div>

          <div className="grid gap-6 xl:grid-cols-[1.18fr_0.82fr]">
            <Card className="rounded-[32px]">
              <CardHeader>
                <div className="flex items-center justify-between gap-4">
                  <div>
                    <CardTitle>请求走势</CardTitle>
                    <CardDescription>占位图表，后续直接替换成真实 dashboard 数据。</CardDescription>
                  </div>
                  <ChartColumn className="size-5 text-primary" />
                </div>
              </CardHeader>
              <CardContent>
                <div className="grid grid-cols-6 gap-3">
                  {requestTrend.map((item) => (
                    <div className="space-y-3 text-center" key={item.label}>
                      <div className="flex h-56 items-end justify-center rounded-[24px] bg-background/70 px-3 py-4">
                        <div
                          className="bar-fill w-full rounded-full"
                          style={{ height: `${item.value}%` }}
                        />
                      </div>
                      <p className="text-xs uppercase tracking-[0.18em] text-muted-foreground">
                        {item.label}
                      </p>
                    </div>
                  ))}
                </div>
              </CardContent>
            </Card>

            <Card className="rounded-[32px]" id="channels">
              <CardHeader>
                <CardTitle>渠道健康状态</CardTitle>
                <CardDescription>
                  渠道模块和 relay 入口已经分离，适合补权重调度与失败重试。
                </CardDescription>
              </CardHeader>
              <CardContent className="space-y-4">
                {channelRows.map((item) => (
                  <div
                    className="rounded-[24px] border border-foreground/10 bg-background/70 px-4 py-4"
                    key={item.name}
                  >
                    <div className="flex items-center justify-between gap-4">
                      <div>
                        <p className="font-display text-lg font-semibold">{item.name}</p>
                        <p className="text-sm text-muted-foreground">
                          {item.provider} · weight {item.weight}
                        </p>
                      </div>
                      <Badge variant={item.status === 'healthy' ? 'success' : 'default'}>
                        {item.status}
                      </Badge>
                    </div>
                  </div>
                ))}
              </CardContent>
            </Card>
          </div>

          <div className="grid gap-6 xl:grid-cols-2">
            <Card className="rounded-[32px]" id="tokens">
              <CardHeader>
                <CardTitle>令牌管理区</CardTitle>
                <CardDescription>
                  当前后端已实现 token 生成、列表和删除骨架，并且采用 hash 存储。
                </CardDescription>
              </CardHeader>
              <CardContent className="space-y-4">
                {tokenRows.map((item) => (
                  <div
                    className="flex flex-col gap-3 rounded-[24px] border border-foreground/10 bg-background/70 px-4 py-4 md:flex-row md:items-center md:justify-between"
                    key={item.prefix}
                  >
                    <div>
                      <p className="font-medium">{item.name}</p>
                      <p className="mt-1 text-sm text-muted-foreground">{item.prefix}</p>
                    </div>
                    <div className="flex items-center gap-3">
                      <Badge variant="primary">{item.quota}</Badge>
                      <Badge variant={item.status === 'active' ? 'success' : 'default'}>
                        {item.status}
                      </Badge>
                    </div>
                  </div>
                ))}
              </CardContent>
            </Card>

            <Card className="rounded-[32px]" id="redeem">
              <CardHeader>
                <CardTitle>兑换码与额度流水</CardTitle>
                <CardDescription>
                  管理员批量生成兑换码、用户自主兑换、管理员手调额度都已经有后端落点。
                </CardDescription>
              </CardHeader>
              <CardContent className="space-y-4">
                {[
                  {
                    icon: Activity,
                    title: 'Redeem batch',
                    text: 'POST /api/v1/admin/redeem-codes/batch',
                  },
                  {
                    icon: Coins,
                    title: 'Claim code',
                    text: 'POST /api/v1/redeem-codes/claim',
                  },
                  {
                    icon: ShieldCheck,
                    title: 'Quota adjust',
                    text: 'POST /api/v1/admin/quota/adjust',
                  },
                ].map((item) => {
                  const Icon = item.icon
                  return (
                    <div
                      className="rounded-[24px] border border-foreground/10 bg-background/70 px-4 py-4"
                      key={item.title}
                    >
                      <div className="flex items-center gap-3">
                        <div className="flex size-11 items-center justify-center rounded-2xl bg-primary text-primary-foreground">
                          <Icon className="size-5" />
                        </div>
                        <div>
                          <p className="font-medium">{item.title}</p>
                          <p className="text-sm text-muted-foreground">{item.text}</p>
                        </div>
                      </div>
                    </div>
                  )
                })}
              </CardContent>
            </Card>
          </div>

          <Card className="rounded-[32px]" id="actions">
            <CardHeader>
              <CardTitle>接口映射</CardTitle>
              <CardDescription>
                这部分能帮助你快速把 UI mock 区替换成真实接口调用。
              </CardDescription>
            </CardHeader>
            <CardContent className="grid gap-4 lg:grid-cols-3">
              {actions.map((item) => (
                <div
                  className="rounded-[24px] border border-foreground/10 bg-foreground px-5 py-5 text-background"
                  key={item.title}
                >
                  <p className="font-display text-lg font-semibold">{item.title}</p>
                  <p className="mt-2 text-sm text-background/70">{item.endpoint}</p>
                  <p className="mt-4 text-sm leading-7 text-background/82">{item.text}</p>
                </div>
              ))}
            </CardContent>
          </Card>
        </main>
      </div>
    </div>
  )
}
