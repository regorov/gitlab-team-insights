export interface PersonMetrics {
  personKey: string;
  name: string;
  username: string;
  avatarUrl?: string;
  email?: string;
  totalCommits: number;
  openedMergeRequests: number;
  mergedMergeRequests: number;
  comments: number;
  lastActivity?: string;
  hidden?: boolean;
  teamId?: number | null;
  teamName?: string;
}

export interface ProjectMetrics {
  projectId: number;
  name: string;
  pathWithNamespace: string;
  webUrl: string;
  totalCommits: number;
  openedMergeRequests: number;
  mergedMergeRequests: number;
  lastActivity?: string;
}

export interface ActivityPoint {
  date: string;
  commits: number;
  mergeRequests: number;
}

export interface Summary {
  totalCommits: number;
  totalMergeRequests: number;
  activePeople: number;
  activeProjects: number;
}

export interface OverviewResponse {
  activities: ActivityPoint[];
  topPeople: PersonMetrics[];
  summary: Summary;
}

export interface SettingsResponse {
  baseUrl: string;
  projectIds: number[];
  groupId?: number;
  lookbackDays: number;
  hasToken: boolean;
  lastSync?: string;
}

export interface CommitReportRow {
  personKey: string;
  name: string;
  username: string;
  daily: Record<number, number>;
  total: number;
}

export interface CommitReport {
  year: number;
  month: number;
  days: number[];
  rows: CommitReportRow[];
}

export interface ProjectCommitReportRow {
  projectId: number;
  name: string;
  daily: Record<number, number>;
  total: number;
}

export interface ProjectCommitReport {
  year: number;
  month: number;
  days: number[];
  rows: ProjectCommitReportRow[];
}

export interface Team {
  id: number;
  name: string;
  description: string;
  updatedAt: string;
}
