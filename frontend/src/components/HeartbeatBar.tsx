import { useTranslation } from 'react-i18next';
import { clsx } from 'clsx';

export interface HeartbeatPoint {
  time: string;
  success: boolean;
  latency_ms: number;
}

interface HeartbeatBarProps {
  beats: HeartbeatPoint[];
  maxBars?: number;
}

export function HeartbeatBar({ beats, maxBars = 60 }: HeartbeatBarProps) {
  const { t } = useTranslation();

  // Take the most recent N beats, pad from the left with empty slots if fewer.
  const recent = beats.slice(-maxBars);
  const empty = maxBars - recent.length;

  return (
    <div className="space-y-1.5">
      <div className="flex items-center justify-between">
        <span className="text-[10px] font-semibold text-gray-500 tracking-wider uppercase">
          {t('services.history')} ({recent.length + empty}PTS)
        </span>
      </div>
      <div className="flex items-end gap-[2px] h-8">
        {Array.from({ length: empty }).map((_, i) => (
          <div
            key={`empty-${i}`}
            className="flex-1 rounded-sm bg-gray-800 h-full"
            style={{ minWidth: 3 }}
          />
        ))}
        {recent.map((beat, i) => (
          <div
            key={`beat-${i}`}
            className={clsx(
              'flex-1 rounded-sm transition-all hover:opacity-80 cursor-default',
              beat.success ? 'bg-green-500' : 'bg-red-500'
            )}
            style={{
              minWidth: 3,
              height: beat.success
                ? `${Math.max(40, Math.min(100, 100 - beat.latency_ms / 10))}%`
                : '100%',
            }}
            title={`${new Date(beat.time).toLocaleString()} - ${
              beat.success
                ? `${beat.latency_ms.toFixed(0)}ms`
                : t('status.down')
            }`}
          />
        ))}
      </div>
      <div className="flex justify-between text-[10px] text-gray-600 font-medium tracking-wider">
        <span>{t('services.past')}</span>
        <span>{t('services.now')}</span>
      </div>
    </div>
  );
}
