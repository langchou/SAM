import { clsx } from 'clsx';
import type { ReactNode } from 'react';

interface MetricCardProps {
  label: string;
  value: string | number;
  icon?: ReactNode;
  trend?: 'up' | 'down' | 'neutral';
  className?: string;
}

export function MetricCard({
  label,
  value,
  icon,
  trend,
  className,
}: MetricCardProps) {
  return (
    <div
      className={clsx(
        'rounded-xl bg-gray-900 border border-gray-800 p-5',
        className
      )}
    >
      <div className="flex items-center justify-between">
        <p className="text-sm font-medium text-gray-400">{label}</p>
        {icon && <div className="text-gray-500">{icon}</div>}
      </div>
      <div className="mt-2 flex items-baseline gap-2">
        <p
          className={clsx(
            'text-2xl font-semibold tracking-tight',
            trend === 'up' && 'text-green-400',
            trend === 'down' && 'text-red-400',
            (!trend || trend === 'neutral') && 'text-white'
          )}
        >
          {value}
        </p>
      </div>
    </div>
  );
}
