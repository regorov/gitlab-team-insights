import { useEffect, useMemo, useState } from 'react';
import {
  Anchor,
  Button,
  Card,
  Group,
  Loader,
  Modal,
  SegmentedControl,
  Stack,
  Table,
  Text,
  TextInput,
} from '@mantine/core';
import { DateValue, MonthPickerInput } from '@mantine/dates';
import { IconSearch } from '@tabler/icons-react';
import dayjs from 'dayjs';
import { Workbook } from 'exceljs';
import { api } from '../api/client';
import { CommitDetail, CommitReport, CommitReportRow } from '../types';

type Metric = 'commits' | 'linesAdded' | 'linesRemoved';

const METRIC_OPTIONS = [
  { label: 'Commits', value: 'commits' },
  { label: 'Lines +', value: 'linesAdded' },
  { label: 'Lines −', value: 'linesRemoved' },
];

function metricData(row: CommitReportRow, metric: Metric): { daily: Record<number, number>; total: number } {
  switch (metric) {
    case 'linesAdded':
      return { daily: row.dailyAdded ?? {}, total: row.totalAdded ?? 0 };
    case 'linesRemoved':
      return { daily: row.dailyRemoved ?? {}, total: row.totalRemoved ?? 0 };
    default:
      return { daily: row.daily, total: row.total };
  }
}

function cellIntensity(value: number, metric: Metric): number {
  if (value <= 0) return 0;
  // commits: scale up at ~10; lines: scale up at ~200
  const scale = metric === 'commits' ? 10 : 200;
  return Math.min(0.2 + value / scale, 0.8);
}

type CommitCalendarCardProps = {
  projectId?: number;
  title?: string;
  height?: number;
};

export function CommitCalendarCard({ projectId, title = 'Commits calendar', height = 400 }: CommitCalendarCardProps) {
  const [month, setMonth] = useState<Date | null>(new Date());
  const [report, setReport] = useState<CommitReport | null>(null);
  const [loading, setLoading] = useState(false);
  const [metric, setMetric] = useState<Metric>('commits');
  const [filter, setFilter] = useState('');
  const [detailModal, setDetailModal] = useState<{
    personKey: string;
    personName: string;
    date: string;
    commits: CommitDetail[] | null;
  } | null>(null);

  const openDetail = (row: CommitReportRow, day: number) => {
    if (!report) return;
    const date = dayjs(new Date(report.year, report.month - 1, day)).format('YYYY-MM-DD');
    setDetailModal({ personKey: row.personKey, personName: row.name || row.username || row.personKey, date, commits: null });
    api.getCommitDetail(row.personKey, date, projectId).then((commits) => {
      setDetailModal((prev) => prev ? { ...prev, commits } : null);
    });
  };

  useEffect(() => {
    if (!month) return;
    const selected = dayjs(month);
    setLoading(true);
    api
      .getCommitReport(selected.year(), selected.month() + 1, projectId)
      .then(setReport)
      .finally(() => setLoading(false));
  }, [month, projectId]);

  const days = useMemo(() => report?.days ?? [], [report]);

  const weekendDays = useMemo(() => {
    if (!report) return new Set<number>();
    const weekends = new Set<number>();
    days.forEach((day) => {
      const dow = dayjs(new Date(report.year, report.month - 1, day)).day();
      if (dow === 0 || dow === 6) weekends.add(day);
    });
    return weekends;
  }, [days, report]);

  const filteredRows = useMemo(() => {
    const rows = report?.rows ?? [];
    const terms = filter.split(';').map((t) => t.trim().toLowerCase()).filter(Boolean);
    if (terms.length === 0) return rows;
    return rows.filter((r) =>
      terms.some(
        (q) =>
          r.name?.toLowerCase().includes(q) ||
          r.username?.toLowerCase().includes(q) ||
          r.personKey?.toLowerCase().includes(q),
      ),
    );
  }, [report, filter]);

  const exportToExcel = async () => {
    if (!report || filteredRows.length === 0) return;
    const workbook = new Workbook();
    const worksheet = workbook.addWorksheet('Activity', {
      views: [{ state: 'frozen', xSplit: 2, ySplit: 1 }],
    });
    const metricLabel = METRIC_OPTIONS.find((o) => o.value === metric)?.label ?? metric;
    worksheet.columns = [
      { header: 'Name', key: 'primary', width: 24 },
      { header: 'Username', key: 'secondary', width: 24 },
      ...days.map((day) => ({ header: String(day), key: `day-${day}`, width: 6 })),
      { header: metricLabel, key: 'total', width: 10 },
    ];
    filteredRows.forEach((row) => {
      const { daily, total } = metricData(row, metric);
      const entry: Record<string, number | string> = {
        primary: row.name || row.username || row.personKey,
        secondary: row.username,
        total,
      };
      days.forEach((day) => {
        entry[`day-${day}`] = daily?.[day] ?? 0;
      });
      worksheet.addRow(entry);
    });
    const headerRow = worksheet.getRow(1);
    headerRow.font = { bold: true };
    headerRow.alignment = { horizontal: 'center' };
    headerRow.eachCell((cell) => {
      cell.fill = { type: 'pattern', pattern: 'solid', fgColor: { argb: 'FFE9ECEF' } };
      cell.border = { bottom: { style: 'thin', color: { argb: 'FFCCCCCC' } } };
    });
    worksheet.eachRow((sheetRow, rowNumber) => {
      if (rowNumber === 1) return;
      sheetRow.getCell('A').font = { bold: true };
      days.forEach((_, index) => {
        const cell = sheetRow.getCell(index + 3);
        const value = Number(cell.value) || 0;
        if (value <= 0) {
          cell.value = '';
        } else {
          const intensity = cellIntensity(value, metric);
          const base = metric === 'linesRemoved' ? { r: 250, g: 82, b: 82 } : { r: 64, g: 192, b: 87 };
          const r = Math.round(255 - (255 - base.r) * intensity);
          const g = Math.round(255 - (255 - base.g) * intensity);
          const b = Math.round(255 - (255 - base.b) * intensity);
          const hex = ((1 << 24) + (r << 16) + (g << 8) + b).toString(16).slice(1).toUpperCase();
          cell.fill = { type: 'pattern', pattern: 'solid', fgColor: { argb: `FF${hex}` } };
        }
      });
      sheetRow.getCell(worksheet.columns.length).font = { bold: true };
    });
    const buffer = await workbook.xlsx.writeBuffer();
    const blob = new Blob([buffer], {
      type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
    });
    const label = dayjs(month).format('YYYY-MM');
    const prefix = projectId ? `commit-report-project-${projectId}` : 'commit-report';
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = `${prefix}-${metric}-${label}.xlsx`;
    link.click();
    URL.revokeObjectURL(url);
  };

  const cellColor = metric === 'linesRemoved'
    ? (intensity: number) => `rgba(250, 82, 82, ${intensity})`
    : (intensity: number) => `rgba(64, 192, 87, ${intensity})`;

  return (
    <Card withBorder>
      <Text fw={600} mb="sm">
        {title}
      </Text>
      <Group justify="space-between" align="flex-end" mb="md" wrap="wrap" gap="sm">
        <Group align="flex-end" gap="sm" wrap="wrap">
          <MonthPickerInput
            label="Month"
            value={month}
            onChange={(v: DateValue) => setMonth(v)}
            maxDate={new Date()}
          />
          <div>
            <Text size="xs" fw={500} mb={4}>
              Metric
            </Text>
            <SegmentedControl
              value={metric}
              onChange={(v) => setMetric(v as Metric)}
              data={METRIC_OPTIONS}
            />
          </div>
          <TextInput
            label="Filter"
            placeholder="name or email…"
            leftSection={<IconSearch size={14} />}
            value={filter}
            onChange={(e) => setFilter(e.currentTarget.value)}
            style={{ width: 200 }}
          />
        </Group>
        <Button disabled={!report || filteredRows.length === 0} onClick={exportToExcel}>
          Download Excel
        </Button>
      </Group>

      {loading && <Loader />}

      {report && filteredRows.length > 0 ? (
        <div style={{ maxHeight: height, maxWidth: '100%', overflowX: 'auto', overflowY: 'auto' }}>
          <Table stickyHeader striped highlightOnHover withTableBorder>
            <Table.Thead>
              <Table.Tr>
                <Table.Th
                  style={{
                    position: 'sticky',
                    left: 0,
                    top: 0,
                    zIndex: 4,
                    backgroundColor: 'var(--mantine-color-body)',
                    borderRight: '1px solid var(--mantine-color-default-border)',
                  }}
                >
                  Name
                </Table.Th>
                {days.map((day) => {
                  const weekend = weekendDays.has(day);
                  return (
                    <Table.Th
                      key={day}
                      style={{
                        position: 'sticky',
                        top: 0,
                        backgroundColor: weekend ? 'rgba(255, 201, 201, 0.8)' : 'var(--mantine-color-body)',
                        color: weekend ? 'var(--mantine-color-red-9)' : undefined,
                        zIndex: 2,
                      }}
                    >
                      {day}
                    </Table.Th>
                  );
                })}
                <Table.Th
                  style={{
                    position: 'sticky',
                    top: 0,
                    right: 0,
                    backgroundColor: 'var(--mantine-color-body)',
                    zIndex: 2,
                  }}
                >
                  Total
                </Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {filteredRows.map((row) => {
                const { daily, total } = metricData(row, metric);
                return (
                  <Table.Tr key={row.personKey}>
                    <Table.Td
                      style={{
                        position: 'sticky',
                        left: 0,
                        backgroundColor: 'var(--mantine-color-body)',
                        zIndex: 2,
                        fontSize: '0.85rem',
                      }}
                    >
                      <Text fw={500} size="sm">
                        {row.name || row.username || row.personKey}
                      </Text>
                      {row.username ? (
                        <Text size="xs" c="dimmed">
                          {row.username}
                        </Text>
                      ) : null}
                    </Table.Td>
                    {days.map((day) => {
                      const value = daily?.[day] ?? 0;
                      const intensity = cellIntensity(value, metric);
                      const clickable = value > 0 && metric === 'commits';
                      return (
                        <Table.Td
                          key={day}
                          onClick={clickable ? () => openDetail(row, day) : undefined}
                          style={{
                            fontSize: '0.8rem',
                            padding: '4px 6px',
                            backgroundColor: value ? cellColor(intensity) : undefined,
                            cursor: clickable ? 'pointer' : undefined,
                          }}
                        >
                          {value || ''}
                        </Table.Td>
                      );
                    })}
                    <Table.Td
                      style={{
                        fontSize: '0.8rem',
                        fontWeight: 600,
                        position: 'sticky',
                        right: 0,
                        backgroundColor: 'var(--mantine-color-body)',
                        zIndex: 1,
                      }}
                    >
                      {total}
                    </Table.Td>
                  </Table.Tr>
                );
              })}
            </Table.Tbody>
          </Table>
        </div>
      ) : !loading ? (
        <Text c="dimmed">No data for selected month</Text>
      ) : null}

      <Modal
        opened={detailModal !== null}
        onClose={() => setDetailModal(null)}
        title={
          detailModal
            ? `${detailModal.personName} — ${detailModal.date}`
            : ''
        }
        size="lg"
      >
        {detailModal?.commits === null ? (
          <Loader />
        ) : detailModal?.commits?.length === 0 ? (
          <Text c="dimmed">No commits found</Text>
        ) : (
          <Stack gap="xs">
            {detailModal?.commits?.map((c) => (
              <div key={c.sha}>
                <Anchor href={c.webUrl} target="_blank" size="sm">
                  {c.title || c.sha.slice(0, 8)}
                </Anchor>
                <Text size="xs" c="dimmed">
                  {dayjs(c.committedAt).format('HH:mm')} · {c.sha.slice(0, 8)}
                </Text>
              </div>
            ))}
          </Stack>
        )}
      </Modal>
    </Card>
  );
}
