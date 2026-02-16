import { OverviewResponse, PersonMetrics, ProjectMetrics, SettingsResponse, CommitReport, Team } from '../types';

export const API_BASE_URL = import.meta.env.VITE_API_BASE_URL ?? 'http://localhost:8080/api';

async function apiFetch<T>(path: string, options?: RequestInit): Promise<T> {
  const response = await fetch(`${API_BASE_URL}${path}`, {
    headers: {
      'Content-Type': 'application/json',
      ...(options?.headers ?? {}),
    },
    ...options,
  });

  if (!response.ok) {
    const errorText = await response.text();
    throw new Error(errorText || `Request failed with ${response.status}`);
  }

  if (response.status === 204) {
    return {} as T;
  }
  return (await response.json()) as T;
}

export const api = {
  getOverview: (days: number) => apiFetch<OverviewResponse>(`/overview?days=${days}`),
  getPeople: () => apiFetch<PersonMetrics[]>('/people'),
  getProjects: () => apiFetch<ProjectMetrics[]>('/projects'),
  getSettings: () => apiFetch<SettingsResponse>('/settings'),
  saveSettings: (payload: { baseUrl: string; token?: string; projectIds: number[]; groupId?: number; lookbackDays: number }) =>
    apiFetch('/settings', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  testConnection: (payload: { baseUrl: string; token: string }) =>
    apiFetch<{ status: string }>('/settings/test', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  triggerSync: () =>
    apiFetch<{ status: string }>('/sync', {
      method: 'POST',
    }),
  getCommitReport: (year: number, month: number) =>
    apiFetch<CommitReport>(`/reports/commits?year=${year}&month=${month}`),
  getTeams: () => apiFetch<Team[]>('/teams'),
  createTeam: (payload: { name: string; description: string }) =>
    apiFetch<Team>('/teams', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  updateTeam: (id: number, payload: { name: string; description: string }) =>
    apiFetch<Team>(`/teams/${id}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  deleteTeam: (id: number) =>
    apiFetch<void>(`/teams/${id}`, {
      method: 'DELETE',
    }),
  assignTeam: (personKey: string, teamId?: number) =>
    apiFetch<{ status: string }>(`/people/${encodeURIComponent(personKey)}/team`, {
      method: 'POST',
      body: JSON.stringify({ teamId }),
    }),
  setPersonHidden: (personKey: string, hidden: boolean) =>
    apiFetch<{ status: string }>(`/people/${encodeURIComponent(personKey)}/hidden`, {
      method: 'POST',
      body: JSON.stringify({ hidden }),
    }),
};
