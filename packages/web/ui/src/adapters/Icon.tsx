import { components } from "@fe-platform/tokens";
import {
  Bell,
  ChartColumn,
  Check,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  CircleAlert,
  ExternalLink,
  Flag,
  House,
  Image,
  Info,
  List,
  type LucideIcon,
  Megaphone,
  Menu,
  MessageCircle,
  Minus,
  Package,
  PanelLeftClose,
  PanelLeftOpen,
  Pencil,
  Plus,
  RefreshCw,
  Search,
  Settings,
  Shield,
  ShoppingCart,
  SlidersHorizontal,
  Star,
  Store,
  Ticket,
  Trash2,
  TriangleAlert,
  Truck,
  Upload,
  User,
  Users,
  Wallet,
  X,
} from "lucide-react";

const ICONS = {
  alert: CircleAlert,
  bell: Bell,
  cart: ShoppingCart,
  chart: ChartColumn,
  chat: MessageCircle,
  check: Check,
  "chevron-down": ChevronDown,
  "chevron-left": ChevronLeft,
  "chevron-right": ChevronRight,
  close: X,
  edit: Pencil,
  "external-link": ExternalLink,
  filter: SlidersHorizontal,
  flag: Flag,
  home: House,
  image: Image,
  info: Info,
  list: List,
  megaphone: Megaphone,
  menu: Menu,
  minus: Minus,
  package: Package,
  "panel-close": PanelLeftClose,
  "panel-open": PanelLeftOpen,
  plus: Plus,
  refresh: RefreshCw,
  search: Search,
  settings: Settings,
  shield: Shield,
  star: Star,
  store: Store,
  ticket: Ticket,
  trash: Trash2,
  truck: Truck,
  upload: Upload,
  user: User,
  users: Users,
  wallet: Wallet,
  warning: TriangleAlert,
} satisfies Record<string, LucideIcon>;

export type IconName = keyof typeof ICONS;

export const iconNames = Object.keys(ICONS) as IconName[];

export interface IconProps {
  name: IconName;
  size?: "sm" | "md" | "lg";
  label?: string;
}

export function Icon({ name, size = "md", label }: IconProps) {
  const Glyph = ICONS[name];
  return (
    <Glyph
      className={components.icon[size]}
      focusable="false"
      {...(label
        ? { role: "img", "aria-label": label, "aria-hidden": undefined }
        : { "aria-hidden": true })}
    />
  );
}
