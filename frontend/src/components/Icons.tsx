import type { ReactNode, SVGProps } from 'react'

type IconProps = SVGProps<SVGSVGElement>

interface SvgProps extends IconProps {
  children: ReactNode
}

function Svg({ children, ...props }: SvgProps) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.75}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      focusable="false"
      {...props}
    >
      {children}
    </svg>
  )
}

/** Product mark: a division sign on a teal-to-indigo tile. */
export function LogoMark({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 40 40" className={className} aria-hidden="true" focusable="false">
      <defs>
        <linearGradient id="calculator-mark-gradient" x1="6" y1="4" x2="34" y2="36" gradientUnits="userSpaceOnUse">
          <stop stopColor="#5eead4" />
          <stop offset="0.55" stopColor="#38bdf8" />
          <stop offset="1" stopColor="#818cf8" />
        </linearGradient>
      </defs>
      <rect x="1" y="1" width="38" height="38" rx="11" fill="#0a1018" />
      <rect x="3" y="3" width="34" height="34" rx="9" fill="url(#calculator-mark-gradient)" />
      <rect x="3" y="3" width="34" height="34" rx="9" fill="none" stroke="white" strokeOpacity="0.22" strokeWidth="1" />
      <circle cx="20" cy="13.2" r="2.5" fill="#04131c" />
      <rect x="11.5" y="18.6" width="17" height="2.8" rx="1.4" fill="#04131c" />
      <circle cx="20" cy="26.8" r="2.5" fill="#04131c" />
    </svg>
  )
}

export function CheckCircleIcon(props: IconProps) {
  return (
    <Svg {...props}>
      <circle cx="12" cy="12" r="9" />
      <path d="m8.5 12.4 2.4 2.4 4.6-5" />
    </Svg>
  )
}

export function AlertTriangleIcon(props: IconProps) {
  return (
    <Svg {...props}>
      <path d="M10.29 3.86 1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0Z" />
      <path d="M12 9v4" />
      <path d="M12 17h.01" />
    </Svg>
  )
}

export function LoaderIcon(props: IconProps) {
  return (
    <Svg {...props}>
      <path d="M21 12a9 9 0 1 1-6.22-8.56" />
    </Svg>
  )
}

export function ArrowRightIcon(props: IconProps) {
  return (
    <Svg {...props}>
      <path d="M5 12h14" />
      <path d="m12 5 7 7-7 7" />
    </Svg>
  )
}

export function BackspaceIcon(props: IconProps) {
  return (
    <Svg {...props}>
      <path d="M21 4H8l-7 8 7 8h13a2 2 0 0 0 2-2V6a2 2 0 0 0-2-2Z" />
      <path d="m18 9-6 6" />
      <path d="m12 9 6 6" />
    </Svg>
  )
}
