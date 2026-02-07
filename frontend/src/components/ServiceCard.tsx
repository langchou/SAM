import { useCallback, useMemo } from 'react';
import { useNavigate } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { clsx } from 'clsx';
import { Zap, Radio } from 'lucide-react';
import { HeartbeatBar, type HeartbeatPoint } from './HeartbeatBar';
import { useApi } from '../hooks/useApi';
import { getServiceMetrics, getServiceUptime } from '../api/metrics';
import type { Service, DashboardServiceStatus, MetricsResult, UptimeResult } from '../api/types';

interface ServiceCardProps {
  service: Service;
  liveStatus?: DashboardServiceStatus;
}

const statusBadgeBg: Record<string, string> = {
  up: 'bg-green-600',
  down: 'bg-red-600',
  degraded: 'bg-yellow-600',
  unknown: 'bg-gray-600',
};

export function ServiceCard({ service, liveStatus }: ServiceCardProps) {
  const navigate = useNavigate();
  const { t } = useTranslation();

  const status = liveStatus?.status ?? service.current_status;
  const latency = liveStatus?.latency_ms;

  const fetchMetrics = useCallback(
    () => getServiceMetrics(service.id, { granularity: '5m' }),
    [service.id]
  );
  const fetchUptime = useCallback(
    () => getServiceUptime(service.id),
    [service.id]
  );

  const { data: metrics } = useApi<MetricsResult>(fetchMetrics, [service.id]);
  const { data: uptime } = useApi<UptimeResult>(fetchUptime, [service.id]);

  const beats: HeartbeatPoint[] = useMemo(() => {
    if (!metrics?.data_points) return [];
    return metrics.data_points.map((dp) => ({
      time: dp.time,
      success: dp.availability_pct > 50,
      latency_ms: dp.avg_latency_ms,
    }));
  }, [metrics]);

  // Get P95 from the latest data point
  const p95 = useMemo(() => {
    if (!metrics?.data_points?.length) return null;
    const last = metrics.data_points[metrics.data_points.length - 1];
    return last.p95_latency_ms ?? null;
  }, [metrics]);

  const availPct = uptime?.availability_pct;
  const successCount = uptime?.success_count ?? 0;
  const totalProbes = uptime?.total_probes ?? 0;

  return (
    <div
      onClick={() => navigate(`/services/${service.id}`)}
      className="cursor-pointer rounded-2xl border border-gray-800 bg-gray-900 p-5 transition-all hover:border-gray-600 hover:shadow-lg hover:shadow-black/20 flex flex-col"
    >
      {/* Header: name + status badge */}
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0 flex-1">
          <h3 className="text-lg font-bold text-white truncate">{service.name}</h3>
          <div className="flex items-center gap-2 mt-1">
            <span className="text-[10px] font-semibold text-gray-400 bg-gray-800 rounded px-1.5 py-0.5 uppercase tracking-wider">
              {service.probe_type}
            </span>
            <span className="text-xs text-gray-500 font-mono truncate">
              {service.target_url}
            </span>
          </div>
        </div>
        <span
          className={clsx(
            'shrink-0 rounded-md px-3 py-1 text-xs font-bold text-white',
            statusBadgeBg[status] ?? statusBadgeBg.unknown
          )}
        >
          {t(`status.${status}`, status)}
        </span>
      </div>

      {/* Metric boxes */}
      <div className="grid grid-cols-2 gap-3 mt-4">
        <div className="rounded-xl bg-gray-800/60 border border-gray-700/50 px-4 py-3">
          <div className="flex items-center gap-1.5 text-[11px] text-gray-400 mb-1.5">
            <Zap size={12} />
            <span>{t('services.responseLatency')}</span>
          </div>
          <div className="flex items-baseline gap-1">
            <span className="text-2xl font-bold text-white" style={{ fontFamily: 'ui-monospace, SFMono-Regular, Menlo, monospace' }}>
              {latency != null && latency > 0 ? latency.toFixed(0) : '--'}
            </span>
            <span className="text-sm text-gray-500">ms</span>
          </div>
        </div>
        <div className="rounded-xl bg-gray-800/60 border border-gray-700/50 px-4 py-3">
          <div className="flex items-center gap-1.5 text-[11px] text-gray-400 mb-1.5">
            <Radio size={12} />
            <span>{t('services.p95Label')}</span>
          </div>
          <div className="flex items-baseline gap-1">
            <span className="text-2xl font-bold text-white" style={{ fontFamily: 'ui-monospace, SFMono-Regular, Menlo, monospace' }}>
              {p95 != null ? p95.toFixed(0) : '--'}
            </span>
            <span className="text-sm text-gray-500">ms</span>
          </div>
        </div>
      </div>

      {/* Availability */}
      <div className="mt-4 rounded-xl bg-gray-800/40 border border-gray-700/30 px-4 py-3">
        <div className="flex items-center justify-between">
          <div>
            <span className="text-xs text-gray-400">{t('services.availability7d')}</span>
            <p className="text-[11px] text-gray-500 mt-0.5">
              {successCount}/{totalProbes} {t('services.successSuffix')}
            </p>
          </div>
          <span
            className={clsx(
              'text-xl font-bold',
              availPct != null && availPct >= 95
                ? 'text-green-400'
                : availPct != null && availPct > 0
                ? 'text-red-400'
                : 'text-gray-500'
            )}
            style={{ fontFamily: 'ui-monospace, SFMono-Regular, Menlo, monospace' }}
          >
            {availPct != null ? `${availPct.toFixed(2)}%` : '--'}
          </span>
        </div>
      </div>

      {/* History heartbeat bar */}
      <div className="mt-4">
        <HeartbeatBar beats={beats} maxBars={60} />
      </div>
    </div>
  );
}
