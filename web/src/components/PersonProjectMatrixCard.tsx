import { useCallback } from 'react';
import { api } from '../api/client';
import { ProjectCommitReport } from '../types';
import { DailyMatrixCard, DailyMatrixReport } from './DailyMatrixCard';

type PersonProjectMatrixCardProps = {
  personKey: string;
};

function toDailyMatrix(report: ProjectCommitReport): DailyMatrixReport {
  return {
    ...report,
    rows: report.rows.map((row) => ({
      key: String(row.projectId),
      primary: row.name || `Project ${row.projectId}`,
      secondary: undefined,
      daily: row.daily,
      total: row.total,
    })),
  };
}

export function PersonProjectMatrixCard({ personKey }: PersonProjectMatrixCardProps) {
  const fetchReport = useCallback(
    (year: number, month: number) => api.getPersonProjectReport(personKey, year, month).then(toDailyMatrix),
    [personKey],
  );

  return (
    <DailyMatrixCard
      title="Repositories activity"
      downloadPrefix={`person-projects-${encodeURIComponent(personKey)}`}
      fetchReport={fetchReport}
      height={400}
    />
  );
}
