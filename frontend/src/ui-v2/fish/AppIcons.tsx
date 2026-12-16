import type { SVGProps } from 'react'
export {
  Archive,
  ArrowClockwise,
  ArrowCounterClockwise,
  ArrowDown,
  ArrowLeft,
  ArrowRight,
  ArrowSquareOut,
  ArrowUp,
  ArrowsClockwise,
  Bell,
  BookOpenText,
  BookmarkSimple,
  CaretDown,
  CaretLeft,
  CaretRight,
  CaretUp,
  ChartBar,
  Check,
  CheckCircle,
  CheckSquare,
  Clock,
  CloudArrowUp,
  Copy,
  Cpu,
  Database,
  DotsSixVertical,
  DotsThree,
  DownloadSimple,
  EnvelopeSimple,
  Eye,
  EyeSlash,
  Fingerprint,
  FloppyDisk,
  FlowArrow,
  FolderOpen,
  Gauge,
  GearSix,
  GitBranch,
  GithubLogo,
  GlobeHemisphereWest,
  HardDrives,
  Info,
  Key,
  List,
  MagnifyingGlass,
  MapPin,
  Monitor,
  MoonStars,
  Palette,
  Pause,
  PencilSimple,
  Play,
  Plug,
  Plus,
  PuzzlePiece,
  Question,
  Robot,
  Scan,
  ShareNetwork,
  ShieldCheck,
  SidebarSimple,
  SlidersHorizontal,
  Sparkle,
  Square,
  SquaresFour,
  Stack,
  Star,
  StopCircle,
  Sun,
  Tag,
  TerminalWindow,
  Trash,
  UploadSimple,
  Users,
  Warning,
  WarningCircle,
  X,
  XCircle,
} from '@phosphor-icons/react'
export type { Icon as PhosphorIcon, IconProps as PhosphorIconProps } from '@phosphor-icons/react'

/**
 * Ant Browser 定制极简几何品牌徽标（双层棱镜浏览器视窗）
 * 24x24 统一视觉安全框，与 Phosphor Duotone 体系完全同源。
 */
export function BrandMarkIcon({ size = 20, ...props }: SVGProps<SVGSVGElement> & { size?: number }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      xmlns="http://www.w3.org/2000/svg"
      aria-hidden="true"
      {...props}
    >
      <rect
        x="3.25"
        y="4.25"
        width="17.5"
        height="15.5"
        rx="4.25"
        fill="currentColor"
        fillOpacity="0.14"
        stroke="currentColor"
        strokeWidth="1.75"
      />
      <path d="M3.75 9.25H20.25" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" />
      <circle cx="6.75" cy="6.85" r="0.9" fill="currentColor" />
      <circle cx="9.6" cy="6.85" r="0.9" fill="currentColor" />
      <path
        d="M12 11.75L15.1 14.5L12 17.25L8.9 14.5L12 11.75Z"
        fill="currentColor"
        fillOpacity="0.28"
        stroke="currentColor"
        strokeWidth="1.55"
        strokeLinejoin="round"
      />
    </svg>
  )
}
