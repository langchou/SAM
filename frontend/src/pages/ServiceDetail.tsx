import { useCallback, useMemo } from 'react';
import { useParams, Link } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import {
  LineChart,
  Line,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  ResponsiveContainer,
} from 'recharts';
import { ArrowLeft } from 'lucide-react';
import { MetricCard } from '../components/MetricCard';
import { StatusBadge } from '../components/StatusBadge';
import { useApi } from '../hooks/useApi';
import { getService } from '../api/services';
import { getServiceMetrics, getServiceUptime, getServiceLatency, getDashboardOverview } from '../api/metrics';
import { listAlertsByService } from '../api/alerts';
import type {
  Service,
  MetricsResult,
  UptimeResult,
  LatencyResult,
  AlertRule,
  DashboardOverview,
} from '../api/types';

export function ServiceDetail() {
  const { id } = useParams<{ id: string }>();
  const { t } = useTranslation();

  const fetchService = useCallback(() => getService(id!), [id]);
  const fetchMetrics = useCallback(
    () => getServiceMetrics(id!, { granularity: '5m' }),
    [id]
  );
  const fetchUptime = useCallback(() => getServiceUptime(id!), [id]);
  const fetchLatency = useCallback(() => getServiceLatency(id!), [id]);
  const fetchAlerts = useCallback(() => listAlertsByService(id!), [id]);
  const fetchOverview = useCallback(() => getDashboardOverview(), []);

  const { data: service, loading: serviceLoading } = useApi<Service>(fetchService, [id]);
  const { data: metrics } = useApi<MetricsResult>(fetchMetrics, [id]);
  const { data: uptime } = useApi<UptimeResult>(fetchUptime, [id]);
  const { data: latency } = useApi<LatencyResult>(fetchLatency, [id]);
  const { data: alerts } = useApi<AlertRule[]>(fetchAlerts, [id]);
  const { data: overview } = useApi<DashboardOverview>(fetchOverview);

  // Get real-time status from dashboard overview (Redis), fallback to DB status.
  const liveStatus = useMemo(() => {
    if (!overview?.services || !id) return null;
    return overview.services.find((s) => s.service_id === id) ?? null;
  }, [overview, id]);

  const currentStatus = liveStatus?.status ?? service?.current_status ?? 'unknown';

  const chartData = (metrics?.data_points ?? []).map((dp) => ({
    time: new Date(dp.time).toLocaleTimeString([], {
      hour: '2-digit',
      minute: '2-digit',
    }),
    avg: Math.round(dp.avg_latency_ms * 100) / 100,
    p95: dp.p95_latency_ms ? Math.round(dp.p95_latency_ms * 100) / 100 : undefined,
  }));

  if (serviceLoading) {
    return (
      <div className="flex h-64 items-center justify-center text-gray-500">
        {t('serviceDetail.loadingService')}
      </div>
    );
  }

  if (!service) {
    return (
      <div className="text-center text-gray-500">
        <p>{t('serviceDetail.serviceNotFound')}</p>
        <Link to="/services" className="text-blue-400 hover:underline mt-2 inline-block">
          {t('serviceDetail.backToServices')}
        </Link>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex items-center gap-3">
        <Link
          to="/services"
          className="p-2 text-gray-400 hover:text-white hover:bg-gray-800 rounded-lg transition-colors"
        >
          <ArrowLeft size={20} />
        </Link>
        <div>
          <h1 className="text-2xl font-bold text-white">{service.name}</h1>
          {service.description && (
            <p className="text-sm text-gray-400 mt-1">{service.description}</p>
          )}
        </div>
        <StatusBadge status={currentStatus} className="ml-auto" />
      </div>

      {/* Service Info */}
      <div className="rounded-xl bg-gray-900 border border-gray-800 p-5">
        <div className="grid grid-cols-2 gap-4 sm:grid-cols-4">
          <div>
            <p className="text-xs text-gray-500 uppercase tracking-wider">{t('serviceDetail.targetUrl')}</p>
            <p className="mt-1 text-sm text-gray-300 font-mono break-all">
              {service.target_url}
            </p>
          </div>
          <div>
            <p className="text-xs text-gray-500 uppercase tracking-wider">{t('serviceDetail.probeType')}</p>
            <p className="mt-1 text-sm text-gray-300 uppercase">{service.probe_type}</p>
          </div>
          <div>
            <p className="text-xs text-gray-500 uppercase tracking-wider">{t('serviceDetail.interval')}</p>
            <p className="mt-1 text-sm text-gray-300 font-mono">
              {(service.probe_interval / 1e9).toFixed(0)}s
            </p>
          </div>
          <div>
            <p className="text-xs text-gray-500 uppercase tracking-wider">{t('serviceDetail.active')}</p>
            <p className="mt-1 text-sm text-gray-300">
              {service.is_active ? t('common.yes') : t('common.no')}
            </p>
          </div>
        </div>
      </div>

      {/* Metric Cards */}
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <MetricCard
          label={t('serviceDetail.uptime')}
          value={
            uptime
              ? `${uptime.availability_pct.toFixed(2)}%`
              : '...'
          }
          trend={
            uptime && uptime.availability_pct >= 99 ? 'up' : uptime && uptime.availability_pct < 95 ? 'down' : 'neutral'
          }
        />
        <MetricCard
          label={t('serviceDetail.avgLatency')}
          value={
            latency ? `${latency.avg_latency_ms.toFixed(1)}ms` : '...'
          }
        />
        <MetricCard
          label={t('serviceDetail.p95Latency')}
          value={
            latency ? `${latency.p95_latency_ms.toFixed(1)}ms` : '...'
          }
        />
        <MetricCard
          label={t('serviceDetail.p99Latency')}
          value={
            latency ? `${latency.p99_latency_ms.toFixed(1)}ms` : '...'
          }
        />
      </div>

      {/* Latency Chart */}
      <div className="rounded-xl bg-gray-900 border border-gray-800 p-5">
        <h2 className="mb-4 text-sm font-medium text-gray-400 uppercase tracking-wider">
          {t('serviceDetail.latencyChart')}
        </h2>
        {chartData.length === 0 ? (
          <div className="flex h-64 items-center justify-center text-gray-500">
            {t('serviceDetail.noMetricsData')}
          </div>
        ) : (
          <ResponsiveContainer width="100%" height={300}>
            <LineChart data={chartData}>
              <CartesianGrid strokeDasharray="3 3" stroke="#374151" />
              <XAxis
                dataKey="time"
                stroke="#6b7280"
                fontSize={11}
                tick={{ fill: '#9ca3af' }}
              />
              <YAxis
                stroke="#6b7280"
                fontSize={11}
                tick={{ fill: '#9ca3af' }}
                label={{
                  value: 'ms',
                  angle: -90,
                  position: 'insideLeft',
                  fill: '#9ca3af',
                  fontSize: 11,
                }}
              />
              <Tooltip
                contentStyle={{
                  backgroundColor: '#1f2937',
                  border: '1px solid #374151',
                  borderRadius: '8px',
                  color: '#f3f4f6',
                }}
              />
              <Line
                type="monotone"
                dataKey="avg"
                name={t('serviceDetail.avgLatencyLabel')}
                stroke="#3b82f6"
                strokeWidth={2}
                dot={false}
              />
              <Line
                type="monotone"
                dataKey="p95"
                name={t('serviceDetail.p95LatencyLabel')}
                stroke="#f59e0b"
                strokeWidth={1.5}
                dot={false}
                strokeDasharray="5 5"
              />
            </LineChart>
          </ResponsiveContainer>
        )}
      </div>

      {/* Alert Rules */}
      <div className="rounded-xl bg-gray-900 border border-gray-800 p-5">
        <h2 className="mb-4 text-sm font-medium text-gray-400 uppercase tracking-wider">
          {t('serviceDetail.alertRules')}
        </h2>
        {!alerts || alerts.length === 0 ? (
          <p className="text-gray-500 text-sm">{t('serviceDetail.noAlertRules')}</p>
        ) : (
          <div className="space-y-2">
            {alerts.map((rule) => (
              <div
                key={rule.id}
                className="flex items-center justify-between rounded-lg bg-gray-800/50 px-4 py-3"
              >
                <div>
                  <p className="text-sm font-medium text-white">{rule.name}</p>
                  <p className="text-xs text-gray-500">
                    {t('serviceDetail.type')}: {rule.rule_type} | {t('serviceDetail.cooldown')}: {(rule.cooldown / 1e9).toFixed(0)}s
                  </p>
                </div>
                <StatusBadge status={rule.is_enabled ? 'ok' : 'unknown'} />
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}
