import { useCallback } from 'react';
import { useNavigate } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import {
  PieChart,
  Pie,
  Cell,
  ResponsiveContainer,
  Tooltip,
} from 'recharts';
import {
  Server,
  AlertTriangle,
  ArrowUpCircle,
  ArrowDownCircle,
  HelpCircle,
} from 'lucide-react';
import { MetricCard } from '../components/MetricCard';
import { StatusBadge } from '../components/StatusBadge';
import { useApi } from '../hooks/useApi';
import { getDashboardOverview } from '../api/metrics';
import { listIncidents } from '../api/incidents';
import type { DashboardOverview, Incident, ApiResponse } from '../api/types';

const STATUS_COLORS: Record<string, string> = {
  up: '#22c55e',
  down: '#ef4444',
  unknown: '#6b7280',
  degraded: '#eab308',
};

export function Dashboard() {
  const navigate = useNavigate();
  const { t } = useTranslation();

  const fetchOverview = useCallback(() => getDashboardOverview(), []);
  const fetchIncidents = useCallback(
    () => listIncidents({ limit: 5, offset: 0 }),
    []
  );

  const { data: overview, loading: overviewLoading } =
    useApi<DashboardOverview>(fetchOverview);
  const { data: incidentsResp, loading: incidentsLoading } =
    useApi<ApiResponse<Incident[]>>(fetchIncidents);

  const incidents = incidentsResp?.data ?? [];

  const pieData = overview
    ? [
        { name: 'up', value: overview.up },
        { name: 'down', value: overview.down },
        { name: 'unknown', value: overview.unknown },
      ].filter((d) => d.value > 0)
    : [];

  return (
    <div className="space-y-6">
      <h1 className="text-2xl font-bold text-white">{t('dashboard.title')}</h1>

      {/* Metric cards */}
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <MetricCard
          label={t('dashboard.totalServices')}
          value={overviewLoading ? '...' : (overview?.total ?? 0)}
          icon={<Server size={20} />}
        />
        <MetricCard
          label={t('dashboard.servicesUp')}
          value={overviewLoading ? '...' : (overview?.up ?? 0)}
          icon={<ArrowUpCircle size={20} />}
          trend="up"
        />
        <MetricCard
          label={t('dashboard.servicesDown')}
          value={overviewLoading ? '...' : (overview?.down ?? 0)}
          icon={<ArrowDownCircle size={20} />}
          trend={overview && overview.down > 0 ? 'down' : 'neutral'}
        />
        <MetricCard
          label={t('dashboard.unknown')}
          value={overviewLoading ? '...' : (overview?.unknown ?? 0)}
          icon={<HelpCircle size={20} />}
        />
      </div>

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
        {/* Status Pie Chart */}
        <div className="rounded-xl bg-gray-900 border border-gray-800 p-5">
          <h2 className="mb-4 text-sm font-medium text-gray-400 uppercase tracking-wider">
            {t('dashboard.statusBreakdown')}
          </h2>
          {overviewLoading ? (
            <div className="flex h-64 items-center justify-center text-gray-500">
              {t('common.loading')}
            </div>
          ) : pieData.length === 0 ? (
            <div className="flex h-64 items-center justify-center text-gray-500">
              {t('dashboard.noServicesMonitored')}
            </div>
          ) : (
            <ResponsiveContainer width="100%" height={260}>
              <PieChart>
                <Pie
                  data={pieData}
                  cx="50%"
                  cy="50%"
                  innerRadius={60}
                  outerRadius={100}
                  paddingAngle={3}
                  dataKey="value"
                  stroke="none"
                >
                  {pieData.map((entry) => (
                    <Cell
                      key={entry.name}
                      fill={STATUS_COLORS[entry.name] ?? '#6b7280'}
                    />
                  ))}
                </Pie>
                <Tooltip
                  contentStyle={{
                    backgroundColor: '#1f2937',
                    border: '1px solid #374151',
                    borderRadius: '8px',
                    color: '#f3f4f6',
                  }}
                  formatter={(value: number, name: string) => [value, t(`status.${name}`, name)]}
                />
              </PieChart>
            </ResponsiveContainer>
          )}
          {/* Legend */}
          <div className="mt-2 flex justify-center gap-6">
            {pieData.map((entry) => (
              <div key={entry.name} className="flex items-center gap-2">
                <span
                  className="inline-block h-3 w-3 rounded-full"
                  style={{
                    backgroundColor:
                      STATUS_COLORS[entry.name] ?? '#6b7280',
                  }}
                />
                <span className="text-xs text-gray-400">
                  {t(`status.${entry.name}`, entry.name)} ({entry.value})
                </span>
              </div>
            ))}
          </div>
        </div>

        {/* Recent Incidents */}
        <div className="rounded-xl bg-gray-900 border border-gray-800 p-5">
          <h2 className="mb-4 text-sm font-medium text-gray-400 uppercase tracking-wider">
            {t('dashboard.recentIncidents')}
          </h2>
          {incidentsLoading ? (
            <div className="flex h-64 items-center justify-center text-gray-500">
              {t('common.loading')}
            </div>
          ) : incidents.length === 0 ? (
            <div className="flex h-64 items-center justify-center text-gray-500">
              {t('dashboard.noIncidentsRecorded')}
            </div>
          ) : (
            <div className="space-y-3">
              {incidents.map((incident) => (
                <div
                  key={incident.id}
                  className="flex items-center justify-between rounded-lg bg-gray-800/50 px-4 py-3 cursor-pointer hover:bg-gray-800 transition-colors"
                  onClick={() => navigate(`/incidents`)}
                >
                  <div className="flex items-center gap-3">
                    <AlertTriangle
                      size={16}
                      className={
                        incident.severity === 'critical'
                          ? 'text-red-400'
                          : incident.severity === 'warning'
                            ? 'text-yellow-400'
                            : 'text-blue-400'
                      }
                    />
                    <div>
                      <p className="text-sm font-medium text-white">
                        {incident.title}
                      </p>
                      <p className="text-xs text-gray-500 font-mono">
                        {new Date(incident.started_at).toLocaleString()}
                      </p>
                    </div>
                  </div>
                  <div className="flex items-center gap-2">
                    <StatusBadge status={incident.severity} />
                    <StatusBadge status={incident.status} />
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
