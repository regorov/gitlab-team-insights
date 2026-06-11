export interface PersonMetrics {
  personKey: string;
  name: string;
  username: string;
  avatarUrl?: string;
  email?: string;
  totalCommits: number;
  linesAdded: number;
  linesRemoved: number;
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
  linesAdded: number;
  linesRemoved: number;
  openedMergeRequests: number;
  mergedMergeRequests: number;
  lastActivity?: string;
}

export interface ActivityPoint {
  date: string;
  commits: number;
  linesAdded: number;
  linesRemoved: number;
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

export interface SyncRun {
  ranAt: string;
  status: string;
  message: string;
}

export interface SyncStatus {
  running: boolean;
  runs: SyncRun[];
}

export interface SettingsResponse {
  baseUrl: string;
  projectIds: number[];
  groupId?: number;
  lookbackDays: number;
  hasToken: boolean;
  jiraBaseUrl: string;
  jiraProjectKeys: string[];
  jiraEmail: string;
  jiraAuthType: string;
  jiraHasToken: boolean;
  confluenceBaseUrl: string;
  confluenceSpaceKeys: string[];
  confluenceEmail: string;
  confluenceHasToken: boolean;
  lastSync?: string;
}

export interface CommitReportRow {
  personKey: string;
  name: string;
  username: string;
  daily: Record<number, number>;
  dailyAdded: Record<number, number>;
  dailyRemoved: Record<number, number>;
  total: number;
  totalAdded: number;
  totalRemoved: number;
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

export interface JiraReportRow {
  personKey: string;
  name: string;
  daily: Record<number, number>;
  total: number;
}

export interface JiraReport {
  year: number;
  month: number;
  days: number[];
  rows: JiraReportRow[];
}

export interface ConfluenceReportRow {
  personKey: string;
  name: string;
  daily: Record<number, number>;
  total: number;
}

export interface ConfluenceMatrix {
  year: number;
  month: number;
  days: number[];
  rows: ConfluenceReportRow[];
}

export interface JiraActivityEvent {
  issueKey: string;
  projectKey: string;
  epicKey?: string;
  component?: string;
  personKey: string;
  personName?: string;
  activityType: string;
  occurredAt: string;
  details?: string;
  changeField?: string;
  changeFrom?: string;
  changeTo?: string;
}

export interface JiraIssue {
  key: string;
  projectKey: string;
  summary?: string;
  issueType?: string;
  status?: string;
  statusCategory?: string;
  priority?: string;
  resolution?: string;
  labels: string[];
  components: string[];
  fixVersions: string[];
  assigneeKey?: string;
  assigneeName?: string;
  reporterKey?: string;
  reporterName?: string;
  parentKey?: string;
  issueCreatedAt?: string;
  issueUpdatedAt?: string;
  dueDate?: string;
  raw?: unknown;
  fetchedAt: string;
}

export interface JiraActivityDay {
  date: string;
  count: number;
}

export interface JiraActivitySummary {
  byDate: JiraActivityDay[];
  byType: Record<string, number>;
  byProject: Record<string, number>;
  total: number;
}

export interface JiraActivityResponse {
  events: JiraActivityEvent[];
  summary: JiraActivitySummary;
}

export interface Team {
  id: number;
  name: string;
  description: string;
  updatedAt: string;
}

export interface CommitDetail {
  sha: string;
  projectId: number;
  personKey: string;
  committedAt: string;
  title: string;
  webUrl: string;
}
