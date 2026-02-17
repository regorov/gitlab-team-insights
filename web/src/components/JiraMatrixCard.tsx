import { useCallback } from 'react';
import { api } from '../api/client';
import { JiraReport } from '../types';
import { DailyMatrixCard, DailyMatrixReport } from './DailyMatrixCard';

function toDailyMatrix(report: JiraReport): DailyMatrixReport {
  return {
    ...report,
    rows: report.rows.map((row) => ({
      key: row.personKey,
      primary: row.name || row.personKey,
      secondary: row.personKey,
      daily: row.daily,
      total: row.total,
    })),
  };
}

export function JiraMatrixCard() {
  const fetchReport = useCallback(
    (year: number, month: number) => api.getJiraReport(year, month).then(toDailyMatrix),
    [],
  );

  return (
    <DailyMatrixCard
      title="Jira activity matrix"
      downloadPrefix="jira-report"
      fetchReport={fetchReport}
      height={420}
    />
  );
}
