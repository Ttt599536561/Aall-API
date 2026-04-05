import {
  ArrowRight,
  Boxes,
  Cable,
  Database,
  Shield,
  Sparkles,
} from 'lucide-react'
import { Link } from 'react-router-dom'

import { SiteHeader } from '@/components/layout/site-header'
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

const capabilities = [
  {
    icon: Cable,
    title: '协议转换与中转',
    description:
      '围绕 OpenAI Chat Completions 统一入口，预留 Claude、Gemini 等 provider adapter 的接入位。',
    points: ['OpenAI 兼容入口', '渠道权重与失败重试', '核心路径限流'],
  },
  {
    icon: Database,
    title: '用户与资产系统',
    description:
      'JWT 认证、Quota 台账、兑换码和管理员手动调额都已经有独立模块和数据模型。',
    points: ['用户注册登录', '额度流水', '兑换码批量生成'],
  },
  {
    icon: Shield,
    title: '安全与运维',
    description:
      '请求 ID、哈希存储 API Key、Docker Compose 部署和管理后台骨架同时到位。',
    points: ['API Key hash', 'Bootstrap admin', 'Docker ready'],
  },
]

const architecture = [
  {
    title: 'server/internal/modules',
    text: '按 auth、tokens、channels、redeem、quota、dashboard、relay 拆开，直接对齐 SPEC。',
  },
  {
    title: 'server/internal/security',
    text: 'JWT、密码哈希和后续支付/网关签名验证都能继续往这里扩展。',
  },
  {
    title: 'web/src/pages',
    text: 'Landing Page 与 Dashboard 分开管理，后续接入真实接口时不会和营销页互相污染。',
  },
]

const deployment = [
  '根目录已经提供 docker-compose.yml，默认带 PostgreSQL、Go API 和 Vite Preview。',
  'server/.env.example 和 web/.env.example 已经补齐，方便本地运行与容器化部署。',
  '前端内置 alias、Tailwind、shadcn 风格组件入口，后续继续扩展不需要重搭工程。',
]

export function LandingPage() {
  return (
    <div className="relative overflow-hidden pb-24">
      <SiteHeader />

      <main className="mx-auto max-w-7xl px-6 pt-10 lg:px-8 lg:pt-16">
        <section
          className="grid items-center gap-8 lg:grid-cols-[1.05fr_0.95fr]"
          id="hero"
        >
          <div className="space-y-8">
            <div className="space-y-5">
              <Badge variant="primary">Inspired by new-api, rebuilt from scratch</Badge>
              <div className="space-y-4">
                <h1 className="font-display text-5xl font-semibold leading-[1.02] tracking-tight text-foreground md:text-6xl">
                  把 OpenAI、Claude、Gemini 汇成一个稳定而干净的统一入口
                </h1>
                <p className="max-w-2xl text-lg leading-8 text-muted-foreground">
                  这个骨架以 Go + Gin + GORM 驱动协议中转和资产系统，用 React +
                  Vite 构建落地页与后台，让认证、渠道、令牌、额度和兑换码都能沿着同一条清晰路径继续实现。
                </p>
              </div>
            </div>

            <div className="flex flex-col gap-3 sm:flex-row">
              <Link
                className={cn(buttonVariants({ variant: 'default', size: 'lg' }))}
                to="/dashboard"
              >
                打开后台骨架
                <ArrowRight className="size-4" />
              </Link>
              <a
                className={cn(buttonVariants({ variant: 'ghost', size: 'lg' }))}
                href="#architecture"
              >
                查看目录设计
              </a>
            </div>

            <div className="grid gap-4 sm:grid-cols-3">
              {[
                { value: '7+', label: '后端业务模块' },
                { value: 'JWT + Key', label: '双鉴权路径' },
                { value: 'Docker', label: '一键部署预留' },
              ].map((item) => (
                <Card className="rounded-[24px]" key={item.label}>
                  <CardContent className="p-5">
                    <p className="font-display text-2xl font-semibold">{item.value}</p>
                    <p className="mt-2 text-sm text-muted-foreground">{item.label}</p>
                  </CardContent>
                </Card>
              ))}
            </div>
          </div>

          <Card className="relative overflow-hidden rounded-[36px] p-2 shadow-glow">
            <div className="absolute -left-12 top-12 size-40 rounded-full bg-secondary/45 blur-3xl" />
            <div className="absolute -right-10 top-0 size-44 rounded-full bg-primary/30 blur-3xl" />
            <div className="absolute bottom-0 right-8 size-36 rounded-full bg-accent/20 blur-3xl" />

            <div className="relative dash-grid rounded-[30px] bg-[rgba(255,255,255,0.72)] p-6 md:p-8">
              <div className="flex items-center justify-between">
                <div>
                  <p className="text-xs uppercase tracking-[0.28em] text-muted-foreground">
                    Core Surface
                  </p>
                  <p className="mt-2 font-display text-2xl font-semibold">
                    Unified Gateway Canvas
                  </p>
                </div>
                <Sparkles className="size-6 text-primary" />
              </div>

              <div className="mt-8 grid gap-4">
                {[
                  {
                    label: 'Ingress',
                    value: 'POST /v1/chat/completions',
                    tone: 'bg-accent text-accent-foreground',
                  },
                  {
                    label: 'Control Plane',
                    value: 'JWT · Tokens · Channels · Redeem',
                    tone: 'bg-white text-foreground',
                  },
                  {
                    label: 'Deploy',
                    value: 'Docker Compose + PostgreSQL',
                    tone: 'bg-secondary/60 text-foreground',
                  },
                ].map((item, index) => (
                  <div
                    className={cn(
                      'rounded-[24px] border border-white/70 p-5 shadow-[0_18px_60px_rgba(19,35,28,0.12)]',
                      item.tone,
                      index === 1 ? 'animate-float' : 'animate-drift',
                    )}
                    key={item.label}
                  >
                    <p className="text-xs uppercase tracking-[0.22em] opacity-70">
                      {item.label}
                    </p>
                    <p className="mt-2 font-display text-lg font-semibold">{item.value}</p>
                  </div>
                ))}
              </div>
            </div>
          </Card>
        </section>

        <section className="mt-24 scroll-mt-24" id="capabilities">
          <div className="mb-8 flex items-end justify-between gap-6">
            <div className="space-y-3">
              <Badge>Capabilities</Badge>
              <h2 className="font-display text-3xl font-semibold md:text-4xl">
                骨架已经把核心边界切好了
              </h2>
            </div>
            <p className="hidden max-w-xl text-sm leading-7 text-muted-foreground lg:block">
              现在补业务逻辑时，你可以直接在模块内部推进，不需要再拆目录、改鉴权路径或重做部署层。
            </p>
          </div>

          <div className="grid gap-5 lg:grid-cols-3">
            {capabilities.map((item) => {
              const Icon = item.icon
              return (
                <Card className="rounded-[28px]" key={item.title}>
                  <CardHeader>
                    <div className="flex size-12 items-center justify-center rounded-2xl bg-accent text-accent-foreground">
                      <Icon className="size-5" />
                    </div>
                    <CardTitle>{item.title}</CardTitle>
                    <CardDescription>{item.description}</CardDescription>
                  </CardHeader>
                  <CardContent className="space-y-3">
                    {item.points.map((point) => (
                      <div
                        className="rounded-2xl border border-foreground/10 bg-background/70 px-4 py-3 text-sm text-muted-foreground"
                        key={point}
                      >
                        {point}
                      </div>
                    ))}
                  </CardContent>
                </Card>
              )
            })}
          </div>
        </section>

        <section className="mt-24 scroll-mt-24" id="architecture">
          <Card className="rounded-[36px] px-6 py-8 lg:px-8">
            <div className="grid gap-8 lg:grid-cols-[0.86fr_1.14fr]">
              <div className="space-y-4">
                <Badge variant="success">Architecture</Badge>
                <h2 className="font-display text-3xl font-semibold md:text-4xl">
                  从目录层就开始对齐 SPEC
                </h2>
                <p className="text-base leading-8 text-muted-foreground">
                  后端围绕模块职责拆分，前端围绕页面类型拆分，后续不管你是先做中转、先做资产系统还是先补后台，都不会互相牵扯。
                </p>
              </div>

              <div className="grid gap-4 md:grid-cols-3">
                {architecture.map((item) => (
                  <div
                    className="rounded-[28px] border border-foreground/10 bg-foreground px-5 py-6 text-background"
                    key={item.title}
                  >
                    <p className="font-display text-lg font-semibold">{item.title}</p>
                    <p className="mt-3 text-sm leading-7 text-background/75">{item.text}</p>
                  </div>
                ))}
              </div>
            </div>
          </Card>
        </section>

        <section className="mt-24 scroll-mt-24" id="deployment">
          <div className="grid gap-5 lg:grid-cols-[0.9fr_1.1fr]">
            <Card className="rounded-[32px] bg-accent text-accent-foreground">
              <CardHeader>
                <Badge className="border-accent-foreground/20 bg-accent-foreground/10 text-accent-foreground">
                  Deployment
                </Badge>
                <CardTitle>部署层也已经同步起步</CardTitle>
                <CardDescription className="text-accent-foreground/75">
                  无论是先本地跑起来，还是直接走 Docker Compose，都不需要额外补工程文件。
                </CardDescription>
              </CardHeader>
              <CardContent className="space-y-3">
                {deployment.map((item) => (
                  <div
                    className="rounded-2xl border border-accent-foreground/10 bg-accent-foreground/10 px-4 py-3 text-sm leading-7"
                    key={item}
                  >
                    {item}
                  </div>
                ))}
              </CardContent>
            </Card>

            <Card className="rounded-[32px]">
              <CardHeader>
                <Badge>Ready for next step</Badge>
                <CardTitle>建议优先补这三块</CardTitle>
                <CardDescription>
                  骨架已经到位，下一步实现时可以优先聚焦最能打通主链路的部分。
                </CardDescription>
              </CardHeader>
              <CardContent className="grid gap-4 md:grid-cols-3">
                {[
                  {
                    title: '真实 relay adapter',
                    text: '接入 OpenAI / Claude / Gemini 的请求转换和失败重试。',
                  },
                  {
                    title: '后台数据接线',
                    text: '把 Dashboard mock 数据切换为 /api/v1/dashboard/overview。',
                  },
                  {
                    title: '支付 Hook',
                    text: '在 payments/provider 接支付宝、微信或 Stripe 的 checkout 逻辑。',
                  },
                ].map((item) => (
                  <div
                    className="rounded-[24px] border border-foreground/10 bg-background/70 px-5 py-5"
                    key={item.title}
                  >
                    <Boxes className="size-5 text-primary" />
                    <p className="mt-4 font-display text-lg font-semibold">{item.title}</p>
                    <p className="mt-2 text-sm leading-7 text-muted-foreground">{item.text}</p>
                  </div>
                ))}
              </CardContent>
            </Card>
          </div>
        </section>
      </main>
    </div>
  )
}
