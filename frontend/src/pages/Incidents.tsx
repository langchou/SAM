import { useState, useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import { ChevronLeft, ChevronRight, MessageSquare } from 'lucide-react';
import { StatusBadge } from '../components/StatusBadge';
import { Modal } from '../components/Modal';
import { useApi } from '../hooks/useApi';
import {
  listIncidents,
  acknowledgeIncident,
  resolveIncident,
  addIncidentNote,
} from '../api/incidents';
import type { Incident, ApiResponse } from '../api/types';

const PAGE_SIZE = 20;

export function Incidents() {
  const { t } = useTranslation();
  const [statusFilter, setStatusFilter] = useState('');
  const [offset, setOffset] = useState(0);
  const [selectedIncident, setSelectedIncident] = useState<Incident | null>(
    null
  );
  const [noteContent, setNoteContent] = useState('');
  const [noteSubmitting, setNoteSubmitting] = useState(false);

  const fetchIncidents = useCallback(
    () =>
      listIncidents({
        limit: PAGE_SIZE,
        offset,
        status: statusFilter || undefined,
      }),
    [offset, statusFilter]
  );

  const { data: resp, loading, refetch } = useApi<ApiResponse<Incident[]>>(
    fetchIncidents,
    [offset, statusFilter]
  );

  const incidents = resp?.data ?? [];
  const total = resp?.meta?.total ?? 0;

  const handleAcknowledge = async (id: string) => {
    try {
      await acknowledgeIncident(id);
      refetch();
      if (selectedIncident?.id === id) {
        setSelectedIncident(null);
      }
    } catch {
      // API errors are handled by the interceptor for 401s;
      // other failures are silently ignored here.
    }
  };

  const handleResolve = async (id: string) => {
    try {
      await resolveIncident(id);
      refetch();
      if (selectedIncident?.id === id) {
        setSelectedIncident(null);
      }
    } catch {
      // API errors are handled by the interceptor for 401s;
      // other failures are silently ignored here.
    }
  };

  const handleAddNote = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedIncident || !noteContent.trim()) return;
    setNoteSubmitting(true);
    try {
      const updated = await addIncidentNote(selectedIncident.id, {
        author: 'user',
        content: noteContent.trim(),
      });
      setSelectedIncident(updated);
      setNoteContent('');
      refetch();
    } finally {
      setNoteSubmitting(false);
    }
  };

  const formatDuration = (startedAt: string, resolvedAt?: string) => {
    const start = new Date(startedAt).getTime();
    const end = resolvedAt ? new Date(resolvedAt).getTime() : Date.now();
    const diffMs = end - start;
    const minutes = Math.floor(diffMs / 60000);
    const hours = Math.floor(minutes / 60);
    if (hours > 0) return `${hours}h ${minutes % 60}m`;
    return `${minutes}m`;
  };

  const canPrev = offset > 0;
  const canNext = offset + PAGE_SIZE < total;

  return (
    <div className="space-y-6">
      <h1 className="text-2xl font-bold text-white">{t('incidents.title')}</h1>

      {/* Filter */}
      <div className="flex items-center gap-3">
        <select
          value={statusFilter}
          onChange={(e) => {
            setStatusFilter(e.target.value);
            setOffset(0);
          }}
          className="rounded-lg border border-gray-700 bg-gray-800 px-3 py-2 text-sm text-white focus:border-blue-500 focus:outline-none"
        >
          <option value="">{t('incidents.allStatuses')}</option>
          <option value="open">{t('incidents.open')}</option>
          <option value="acknowledged">{t('incidents.acknowledged')}</option>
          <option value="resolved">{t('incidents.resolved')}</option>
        </select>
      </div>

      {/* Incident list */}
      {loading ? (
        <div className="flex h-64 items-center justify-center text-gray-500">
          {t('incidents.loadingIncidents')}
        </div>
      ) : incidents.length === 0 ? (
        <div className="rounded-xl border border-gray-800 bg-gray-900 p-8 text-center text-gray-500">
          {t('incidents.noIncidentsFound')}
        </div>
      ) : (
        <div className="space-y-3">
          {incidents.map((incident) => (
            <div
              key={incident.id}
              className="rounded-xl bg-gray-900 border border-gray-800 px-5 py-4"
            >
              <div className="flex items-start justify-between">
                <div className="space-y-1">
                  <p className="text-sm font-medium text-white">
                    {incident.title}
                  </p>
                  <div className="flex items-center gap-3 text-xs text-gray-500">
                    <span className="font-mono">
                      {new Date(incident.started_at).toLocaleString()}
                    </span>
                    <span>
                      {t('incidents.duration')}: {formatDuration(incident.started_at, incident.resolved_at)}
                    </span>
                    <span className="font-mono">
                      {t('incidents.service')}: {incident.service_id}
                    </span>
                  </div>
                </div>
                <div className="flex items-center gap-2">
                  <StatusBadge status={incident.severity} />
                  <StatusBadge status={incident.status} />
                </div>
              </div>

              {/* Actions */}
              <div className="mt-3 flex gap-2">
                {incident.status === 'open' && (
                  <button
                    onClick={() => handleAcknowledge(incident.id)}
                    className="rounded-lg border border-blue-500/30 bg-blue-500/10 px-3 py-1.5 text-xs font-medium text-blue-400 hover:bg-blue-500/20 transition-colors"
                  >
                    {t('incidents.acknowledge')}
                  </button>
                )}
                {incident.status !== 'resolved' && (
                  <button
                    onClick={() => handleResolve(incident.id)}
                    className="rounded-lg border border-green-500/30 bg-green-500/10 px-3 py-1.5 text-xs font-medium text-green-400 hover:bg-green-500/20 transition-colors"
                  >
                    {t('incidents.resolve')}
                  </button>
                )}
                <button
                  onClick={() => setSelectedIncident(incident)}
                  className="flex items-center gap-1 rounded-lg border border-gray-700 px-3 py-1.5 text-xs text-gray-400 hover:text-white hover:border-gray-600 transition-colors"
                >
                  <MessageSquare size={12} />
                  {t('incidents.notes')} ({incident.notes?.length ?? 0})
                </button>
              </div>
            </div>
          ))}
        </div>
      )}

      {/* Pagination */}
      {total > PAGE_SIZE && (
        <div className="flex items-center justify-between">
          <span className="text-sm text-gray-500">
            {t('common.showing', { from: offset + 1, to: Math.min(offset + PAGE_SIZE, total), total })}
          </span>
          <div className="flex gap-2">
            <button
              disabled={!canPrev}
              onClick={() => setOffset((prev) => Math.max(0, prev - PAGE_SIZE))}
              className="flex items-center gap-1 rounded-lg border border-gray-700 bg-gray-800 px-3 py-1.5 text-sm text-gray-400 hover:text-white disabled:opacity-40 disabled:cursor-not-allowed"
            >
              <ChevronLeft size={14} />
              {t('common.previous')}
            </button>
            <button
              disabled={!canNext}
              onClick={() => setOffset((prev) => prev + PAGE_SIZE)}
              className="flex items-center gap-1 rounded-lg border border-gray-700 bg-gray-800 px-3 py-1.5 text-sm text-gray-400 hover:text-white disabled:opacity-40 disabled:cursor-not-allowed"
            >
              {t('common.next')}
              <ChevronRight size={14} />
            </button>
          </div>
        </div>
      )}

      {/* Incident Detail Modal */}
      <Modal
        open={!!selectedIncident}
        onClose={() => setSelectedIncident(null)}
        title={selectedIncident?.title ?? t('incidents.title')}
      >
        {selectedIncident && (
          <div className="space-y-4">
            <div className="flex gap-2">
              <StatusBadge status={selectedIncident.severity} />
              <StatusBadge status={selectedIncident.status} />
            </div>

            <div className="text-sm text-gray-400 space-y-1">
              <p>
                {t('incidents.started')}:{' '}
                <span className="font-mono text-gray-300">
                  {new Date(selectedIncident.started_at).toLocaleString()}
                </span>
              </p>
              {selectedIncident.acknowledged_at && (
                <p>
                  {t('incidents.acknowledgedAt')}:{' '}
                  <span className="font-mono text-gray-300">
                    {new Date(
                      selectedIncident.acknowledged_at
                    ).toLocaleString()}
                  </span>
                </p>
              )}
              {selectedIncident.resolved_at && (
                <p>
                  {t('incidents.resolvedAt')}:{' '}
                  <span className="font-mono text-gray-300">
                    {new Date(selectedIncident.resolved_at).toLocaleString()}
                  </span>
                </p>
              )}
            </div>

            {/* Notes Timeline */}
            <div>
              <h3 className="text-sm font-medium text-gray-400 mb-2">
                {t('incidents.timeline')}
              </h3>
              {selectedIncident.notes && selectedIncident.notes.length > 0 ? (
                <div className="space-y-2 max-h-48 overflow-y-auto">
                  {selectedIncident.notes.map((note, idx) => (
                    <div
                      key={idx}
                      className="rounded-lg bg-gray-800/50 px-3 py-2"
                    >
                      <div className="flex items-center justify-between text-xs text-gray-500">
                        <span>{note.author}</span>
                        <span className="font-mono">
                          {new Date(note.timestamp).toLocaleString()}
                        </span>
                      </div>
                      <p className="mt-1 text-sm text-gray-300">
                        {note.content}
                      </p>
                    </div>
                  ))}
                </div>
              ) : (
                <p className="text-sm text-gray-500">{t('incidents.noNotesYet')}</p>
              )}
            </div>

            {/* Add Note Form */}
            <form onSubmit={handleAddNote} className="flex gap-2">
              <input
                type="text"
                value={noteContent}
                onChange={(e) => setNoteContent(e.target.value)}
                placeholder={t('incidents.addNotePlaceholder')}
                className="flex-1 rounded-lg border border-gray-700 bg-gray-800 px-3 py-2 text-sm text-white placeholder-gray-500 focus:border-blue-500 focus:outline-none"
              />
              <button
                type="submit"
                disabled={noteSubmitting || !noteContent.trim()}
                className="rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-500 transition-colors disabled:opacity-50"
              >
                {t('common.add')}
              </button>
            </form>
          </div>
        )}
      </Modal>
    </div>
  );
}
