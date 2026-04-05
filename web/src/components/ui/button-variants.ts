import { cva } from 'class-variance-authority'

export const buttonVariants = cva(
  'inline-flex items-center justify-center gap-2 rounded-full font-medium transition-all duration-300 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 disabled:pointer-events-none disabled:opacity-60',
  {
    variants: {
      variant: {
        default:
          'bg-foreground text-background shadow-glow hover:-translate-y-0.5 hover:bg-accent hover:text-accent-foreground',
        secondary:
          'bg-primary text-primary-foreground hover:-translate-y-0.5 hover:bg-secondary hover:text-secondary-foreground',
        ghost:
          'border border-foreground/15 bg-white/50 text-foreground hover:bg-white/85',
      },
      size: {
        default: 'h-11 px-5 text-sm',
        sm: 'h-9 px-4 text-sm',
        lg: 'h-12 px-6 text-base',
      },
    },
    defaultVariants: {
      variant: 'default',
      size: 'default',
    },
  },
)

