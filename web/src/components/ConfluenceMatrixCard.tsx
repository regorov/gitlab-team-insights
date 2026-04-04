import { useCallback } from 'react';
import { api } from '../api/client';
import { ConfluenceMatrix, DailyMatrixReport } from '../types';
import { DailyMatrixCard } from './DailyMatrixCard';

function toDailyMatrix(report: ConfluenceMatrix): DailyMatrixReport {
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

export function ConfluenceMatrixCard() {
  const fetchReport = useCallback(
    (year: number, month: number) => api.getConfluenceReport(year, month).then(toDailyMatrix),
    [],
  );

  return (
    <DailyMatrixCard
      title="Confluence activity matrix"
      downloadPrefix="confluence-report"
      fetchReport={fetchReport}
      height={420}
    />
  );
}
