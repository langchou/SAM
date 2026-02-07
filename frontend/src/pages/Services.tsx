import { useState, useCallback, useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { Search, Plus } from 'lucide-react';
import { ServiceCard } from '../components/ServiceCard';
import { CreateServiceModal } from '../components/CreateServiceModal';
import { useApi } from '../hooks/useApi';
import { listServices } from '../api/services';
import { getDashboardOverview } from '../api/metrics';
import type { Service, ApiResponse, DashboardOverview, DashboardServiceStatus } from '../api/types';

export function Services() {
  const { t } = useTranslation();
  const [search, setSearch] = useState('');
  const [statusFilter, setStatusFilter] = useState('');
  const [modalOpen, setModalOpen] = useState(false);

  const fetchServices = useCallback(
    () => listServices({ limit: 100, status: statusFilter || undefined }),
    [statusFilter]
  );
  const fetchOverview = useCallback(() => getDashboardOverview(), []);

  const { data: resp, loading, refetch } = useApi<ApiResponse<Service[]>>(fetchServices, [
    statusFilter,
  ]);
  const { data: overview, refetch: refetchOverview } = useApi<DashboardOverview>(fetchOverview);

  const services = resp?.data ?? [];

  // Build a lookup map from dashboard overview for real-time status.
  const liveStatusMap = useMemo(() => {
    const map = new Map<string, DashboardServiceStatus>();
    if (overview?.services) {
      for (const s of overview.services) {
        map.set(s.service_id, s);
      }
    }
    return map;
  }, [overview]);

  // Client-side name search.
  const filteredServices = search
    ? services.filter((s) =>
        s.name.toLowerCase().includes(search.toLowerCase())
      )
    : services;

  // Summary counts from overview.
  const upCount = overview?.up ?? 0;
  const downCount = overview?.down ?? 0;
  const totalCount = overview?.total ?? services.length;

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-bold text-white">{t('services.title')}</h1>
          <div className="flex items-center gap-4 mt-1 text-sm">
            <span className="flex items-center gap-1.5">
              <span className="h-2 w-2 rounded-full bg-green-500" />
              <span className="text-gray-400">{upCount} {t('services.up')}</span>
            </span>
            {downCount > 0 && (
              <span className="flex items-center gap-1.5">
                <span className="h-2 w-2 rounded-full bg-red-500" />
                <span className="text-gray-400">{downCount} {t('services.down')}</span>
              </span>
            )}
            <span className="text-gray-600">{totalCount} {t('services.total')}</span>
          </div>
        </div>
        <button
          onClick={() => setModalOpen(true)}
          className="flex items-center gap-2 rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-500 transition-colors"
        >
          <Plus size={16} />
          {t('services.createService')}
        </button>
      </div>

      {/* Filters */}
      <div className="flex flex-wrap items-center gap-3">
        <div className="relative flex-1 max-w-sm">
          <Search
            size={16}
            className="absolute left-3 top-1/2 -translate-y-1/2 text-gray-500"
          />
          <input
            type="text"
            placeholder={t('services.searchPlaceholder')}
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            className="w-full rounded-lg border border-gray-700 bg-gray-800 py-2 pl-9 pr-3 text-sm text-white placeholder-gray-500 focus:border-blue-500 focus:outline-none"
          />
        </div>

        <select
          value={statusFilter}
          onChange={(e) => setStatusFilter(e.target.value)}
          className="rounded-lg border border-gray-700 bg-gray-800 px-3 py-2 text-sm text-white focus:border-blue-500 focus:outline-none"
        >
          <option value="">{t('services.allStatuses')}</option>
          <option value="up">{t('services.up')}</option>
          <option value="down">{t('services.down')}</option>
          <option value="degraded">{t('services.degraded')}</option>
          <option value="unknown">{t('services.unknown')}</option>
        </select>
      </div>

      {/* Service Cards */}
      {loading ? (
        <div className="flex h-64 items-center justify-center text-gray-500">
          {t('services.loadingServices')}
        </div>
      ) : filteredServices.length === 0 ? (
        <div className="rounded-xl border border-gray-800 bg-gray-900 p-8 text-center text-gray-500">
          {t('services.noServicesFound')}
        </div>
      ) : (
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
          {filteredServices.map((service) => (
            <ServiceCard
              key={service.id}
              service={service}
              liveStatus={liveStatusMap.get(service.id)}
            />
          ))}
        </div>
      )}

      {/* Create Service Modal */}
      <CreateServiceModal
        open={modalOpen}
        onClose={() => setModalOpen(false)}
        onCreated={() => {
          setModalOpen(false);
          refetch();
          refetchOverview();
        }}
      />
    </div>
  );
}
