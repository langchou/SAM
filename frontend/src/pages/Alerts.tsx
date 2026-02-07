import { useState, useCallback, useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { Plus, Trash2, ToggleLeft, ToggleRight } from 'lucide-react';
import { StatusBadge } from '../components/StatusBadge';
import { Modal } from '../components/Modal';
import { useApi } from '../hooks/useApi';
import { listServices } from '../api/services';
import {
  listAlertsByService,
  createAlertRule,
  updateAlertRule,
  deleteAlertRule,
} from '../api/alerts';
import type {
  Service,
  AlertRule,
  ApiResponse,
  AlertRuleType,
} from '../api/types';

export function Alerts() {
  const { t } = useTranslation();
  const [modalOpen, setModalOpen] = useState(false);
  const [selectedServiceId, setSelectedServiceId] = useState('');

  // Form state
  const [formName, setFormName] = useState('');
  const [formRuleType, setFormRuleType] = useState<AlertRuleType>('consecutive_failure');
  const [formThreshold, setFormThreshold] = useState('3');
  const [formChannelType, setFormChannelType] = useState('');
  const [formChannelUrl, setFormChannelUrl] = useState('');
  const [formChannelSecret, setFormChannelSecret] = useState('');
  const [formSubmitting, setFormSubmitting] = useState(false);

  const fetchServices = useCallback(
    () => listServices({ limit: 100, offset: 0 }),
    []
  );
  const { data: servicesResp } = useApi<ApiResponse<Service[]>>(fetchServices);
  const services = servicesResp?.data ?? [];

  // Track alerts per service.
  const [allAlerts, setAllAlerts] = useState<
    Array<AlertRule & { service_name?: string }>
  >([]);
  const [alertsLoading, setAlertsLoading] = useState(true);

  const loadAlerts = useCallback(async () => {
    if (services.length === 0) {
      setAlertsLoading(false);
      return;
    }
    setAlertsLoading(true);
    try {
      const results = await Promise.all(
        services.map(async (svc) => {
          const rules = await listAlertsByService(svc.id);
          return rules.map((r) => ({ ...r, service_name: svc.name }));
        })
      );
      setAllAlerts(results.flat());
    } catch {
      // silently fail
    } finally {
      setAlertsLoading(false);
    }
  }, [services]);

  // Load alerts when services are available.
  useEffect(() => {
    loadAlerts();
  }, [loadAlerts]);

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedServiceId || !formName) return;

    setFormSubmitting(true);
    try {
      const config: Record<string, unknown> = {};
      if (formRuleType === 'consecutive_failure') {
        config.threshold = parseInt(formThreshold) || 3;
      } else if (formRuleType === 'latency_threshold') {
        config.threshold_ms = parseFloat(formThreshold) || 1000;
      } else if (formRuleType === 'sla_breach') {
        config.target_pct = parseFloat(formThreshold) || 99.9;
      }

      const notifyChannels = formChannelType && formChannelUrl
        ? [{ type: formChannelType, url: formChannelUrl, secret: formChannelSecret || undefined }]
        : undefined;

      await createAlertRule(selectedServiceId, {
        name: formName,
        rule_type: formRuleType,
        config,
        notify_channels: notifyChannels,
        is_enabled: true,
      });

      // Reload alerts.
      setModalOpen(false);
      setFormName('');
      setFormThreshold('3');
      setFormChannelType('');
      setFormChannelUrl('');
      setFormChannelSecret('');
      await loadAlerts();
    } finally {
      setFormSubmitting(false);
    }
  };

  const handleToggle = async (alert: AlertRule) => {
    try {
      await updateAlertRule(alert.id, { is_enabled: !alert.is_enabled });
      await loadAlerts();
    } catch {
      // Silently handle -- 401s are caught by the interceptor.
    }
  };

  const handleDelete = async (alertId: string) => {
    if (!window.confirm(t('alerts.deleteConfirm'))) return;
    try {
      await deleteAlertRule(alertId);
      await loadAlerts();
    } catch {
      // Silently handle -- 401s are caught by the interceptor.
    }
  };

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold text-white">{t('alerts.title')}</h1>
        <button
          onClick={() => setModalOpen(true)}
          className="flex items-center gap-2 rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-500 transition-colors"
        >
          <Plus size={16} />
          {t('alerts.newRule')}
        </button>
      </div>

      {/* Alert list */}
      {alertsLoading ? (
        <div className="flex h-64 items-center justify-center text-gray-500">
          {t('alerts.loadingAlerts')}
        </div>
      ) : allAlerts.length === 0 ? (
        <div className="rounded-xl border border-gray-800 bg-gray-900 p-8 text-center text-gray-500">
          {t('alerts.noAlertRules')}
        </div>
      ) : (
        <div className="space-y-3">
          {allAlerts.map((alert) => (
            <div
              key={alert.id}
              className="flex items-center justify-between rounded-xl bg-gray-900 border border-gray-800 px-5 py-4"
            >
              <div className="space-y-1">
                <p className="text-sm font-medium text-white">{alert.name}</p>
                <p className="text-xs text-gray-500">
                  {t('alerts.serviceLabel')}: {alert.service_name ?? alert.service_id} | {t('alerts.typeLabel')}:{' '}
                  <span className="font-mono">{alert.rule_type}</span>
                </p>
              </div>
              <div className="flex items-center gap-3">
                <StatusBadge
                  status={alert.is_enabled ? 'ok' : 'unknown'}
                />
                <button
                  onClick={() => handleToggle(alert)}
                  className="p-1.5 text-gray-400 hover:text-white transition-colors"
                  title={alert.is_enabled ? t('alerts.disable') : t('alerts.enable')}
                >
                  {alert.is_enabled ? (
                    <ToggleRight size={20} />
                  ) : (
                    <ToggleLeft size={20} />
                  )}
                </button>
                <button
                  onClick={() => handleDelete(alert.id)}
                  className="p-1.5 text-gray-400 hover:text-red-400 transition-colors"
                  title={t('common.delete')}
                >
                  <Trash2 size={16} />
                </button>
              </div>
            </div>
          ))}
        </div>
      )}

      {/* Create Modal */}
      <Modal
        open={modalOpen}
        onClose={() => setModalOpen(false)}
        title={t('alerts.createAlertRule')}
      >
        <form onSubmit={handleCreate} className="space-y-4">
          <div>
            <label className="block text-sm font-medium text-gray-400 mb-1">
              {t('alerts.service')}
            </label>
            <select
              value={selectedServiceId}
              onChange={(e) => setSelectedServiceId(e.target.value)}
              required
              className="w-full rounded-lg border border-gray-700 bg-gray-800 px-3 py-2 text-sm text-white focus:border-blue-500 focus:outline-none"
            >
              <option value="">{t('alerts.selectService')}</option>
              {services.map((svc) => (
                <option key={svc.id} value={svc.id}>
                  {svc.name}
                </option>
              ))}
            </select>
          </div>

          <div>
            <label className="block text-sm font-medium text-gray-400 mb-1">
              {t('alerts.ruleName')}
            </label>
            <input
              type="text"
              value={formName}
              onChange={(e) => setFormName(e.target.value)}
              required
              placeholder={t('alerts.ruleNamePlaceholder')}
              className="w-full rounded-lg border border-gray-700 bg-gray-800 px-3 py-2 text-sm text-white placeholder-gray-500 focus:border-blue-500 focus:outline-none"
            />
          </div>

          <div>
            <label className="block text-sm font-medium text-gray-400 mb-1">
              {t('alerts.ruleType')}
            </label>
            <select
              value={formRuleType}
              onChange={(e) =>
                setFormRuleType(e.target.value as AlertRuleType)
              }
              className="w-full rounded-lg border border-gray-700 bg-gray-800 px-3 py-2 text-sm text-white focus:border-blue-500 focus:outline-none"
            >
              <option value="consecutive_failure">{t('alerts.consecutiveFailure')}</option>
              <option value="latency_threshold">{t('alerts.latencyThreshold')}</option>
              <option value="sla_breach">{t('alerts.slaBreach')}</option>
            </select>
          </div>

          <div>
            <label className="block text-sm font-medium text-gray-400 mb-1">
              {formRuleType === 'consecutive_failure'
                ? t('alerts.failureThreshold')
                : formRuleType === 'latency_threshold'
                  ? t('alerts.latencyThresholdMs')
                  : t('alerts.slaTarget')}
            </label>
            <input
              type="number"
              value={formThreshold}
              onChange={(e) => setFormThreshold(e.target.value)}
              required
              className="w-full rounded-lg border border-gray-700 bg-gray-800 px-3 py-2 text-sm text-white focus:border-blue-500 focus:outline-none font-mono"
            />
          </div>

          <div>
            <label className="block text-sm font-medium text-gray-400 mb-1">
              {t('alerts.notifyChannel')}
            </label>
            <select
              value={formChannelType}
              onChange={(e) => setFormChannelType(e.target.value)}
              className="w-full rounded-lg border border-gray-700 bg-gray-800 px-3 py-2 text-sm text-white focus:border-blue-500 focus:outline-none"
            >
              <option value="">{t('alerts.channelNone')}</option>
              <option value="webhook">{t('alerts.channelWebhook')}</option>
              <option value="dingtalk">{t('alerts.channelDingtalk')}</option>
              <option value="feishu">{t('alerts.channelFeishu')}</option>
            </select>
          </div>

          {formChannelType && (
            <div>
              <label className="block text-sm font-medium text-gray-400 mb-1">
                {t('alerts.channelUrl')}
              </label>
              <input
                type="url"
                value={formChannelUrl}
                onChange={(e) => setFormChannelUrl(e.target.value)}
                required
                placeholder={t('alerts.channelUrlPlaceholder')}
                className="w-full rounded-lg border border-gray-700 bg-gray-800 px-3 py-2 text-sm text-white placeholder-gray-500 focus:border-blue-500 focus:outline-none font-mono"
              />
            </div>
          )}

          {formChannelType && (formChannelType === 'dingtalk' || formChannelType === 'feishu') && (
            <div>
              <label className="block text-sm font-medium text-gray-400 mb-1">
                {t('alerts.channelSecret')}
              </label>
              <input
                type="password"
                value={formChannelSecret}
                onChange={(e) => setFormChannelSecret(e.target.value)}
                placeholder={t('alerts.channelSecretPlaceholder')}
                className="w-full rounded-lg border border-gray-700 bg-gray-800 px-3 py-2 text-sm text-white placeholder-gray-500 focus:border-blue-500 focus:outline-none font-mono"
              />
            </div>
          )}

          <div className="flex justify-end gap-3 pt-2">
            <button
              type="button"
              onClick={() => setModalOpen(false)}
              className="rounded-lg border border-gray-700 px-4 py-2 text-sm text-gray-400 hover:text-white transition-colors"
            >
              {t('common.cancel')}
            </button>
            <button
              type="submit"
              disabled={formSubmitting}
              className="rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-500 transition-colors disabled:opacity-50"
            >
              {formSubmitting ? t('common.creating') : t('common.create')}
            </button>
          </div>
        </form>
      </Modal>
    </div>
  );
}
