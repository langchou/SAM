import { clsx } from 'clsx';
import { useTranslation } from 'react-i18next';

type StatusVariant =
  | 'up'
  | 'down'
  | 'degraded'
  | 'unknown'
  | 'ok'
  | 'firing'
  | 'acknowledged'
  | 'open'
  | 'resolved'
  | 'critical'
  | 'warning'
  | 'info';

interface StatusBadgeProps {
  status: string;
  className?: string;
}

const variantStyles: Record<StatusVariant, string> = {
  up: 'bg-green-500/15 text-green-400 border-green-500/25',
  down: 'bg-red-500/15 text-red-400 border-red-500/25',
  degraded: 'bg-yellow-500/15 text-yellow-400 border-yellow-500/25',
  unknown: 'bg-gray-500/15 text-gray-400 border-gray-500/25',
  ok: 'bg-green-500/15 text-green-400 border-green-500/25',
  firing: 'bg-red-500/15 text-red-400 border-red-500/25',
  acknowledged: 'bg-blue-500/15 text-blue-400 border-blue-500/25',
  open: 'bg-red-500/15 text-red-400 border-red-500/25',
  resolved: 'bg-green-500/15 text-green-400 border-green-500/25',
  critical: 'bg-red-500/15 text-red-400 border-red-500/25',
  warning: 'bg-yellow-500/15 text-yellow-400 border-yellow-500/25',
  info: 'bg-blue-500/15 text-blue-400 border-blue-500/25',
};

export function StatusBadge({ status, className }: StatusBadgeProps) {
  const { t } = useTranslation();
  const variant = status.toLowerCase() as StatusVariant;
  const styles = variantStyles[variant] ?? variantStyles.unknown;

  return (
    <span
      className={clsx(
        'inline-flex items-center rounded-full border px-2.5 py-0.5 text-xs font-medium',
        styles,
        className
      )}
    >
      {t(`status.${status.toLowerCase()}`, status)}
    </span>
  );
}
