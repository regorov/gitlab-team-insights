import { useCallback } from 'react';
import { api } from '../api/client';
import { CommitReport } from '../types';
import { DailyMatrixCard, DailyMatrixReport } from './DailyMatrixCard';

type CommitCalendarCardProps = {
  projectId?: number;
  title?: string;
  height?: number;
};

function toDailyMatrix(report: CommitReport): DailyMatrixReport {
  return {
    ...report,
    rows: report.rows.map((row) => ({
      key: row.personKey,
      primary: row.name || row.username || row.personKey,
      secondary: row.username,
      daily: row.daily,
      total: row.total,
    })),
  };
}

export function CommitCalendarCard({ projectId, title = 'Commits calendar', height }: CommitCalendarCardProps) {
  const fetchReport = useCallback(
    (year: number, month: number) => api.getCommitReport(year, month, projectId).then(toDailyMatrix),
    [projectId],
  );

  return (
    <DailyMatrixCard
      title={title}
      height={height}
      downloadPrefix={projectId ? `commit-report-project-${projectId}` : 'commit-report'}
      fetchReport={fetchReport}
    />
  );
}
