import { useEffect, useMemo, useState } from 'react';
import { Button, Card, Group, Loader, Table, Text, TextInput } from '@mantine/core';
import { DateValue, MonthPickerInput } from '@mantine/dates';
import { IconSearch } from '@tabler/icons-react';
import dayjs from 'dayjs';
import { Workbook } from 'exceljs';

export type DailyMatrixRow = {
  key: string;
  primary: string;
  secondary?: string;
  daily: Record<number, number>;
  total: number;
};

export type DailyMatrixReport = {
  year: number;
  month: number;
  days: number[];
  rows: DailyMatrixRow[];
};

type DailyMatrixCardProps = {
  title: string;
  height?: number;
  downloadPrefix: string;
  fetchReport: (year: number, month: number) => Promise<DailyMatrixReport>;
};

export function DailyMatrixCard({ title, height = 400, downloadPrefix, fetchReport }: DailyMatrixCardProps) {
  const [month, setMonth] = useState<Date | null>(new Date());
  const [report, setReport] = useState<DailyMatrixReport | null>(null);
  const [loading, setLoading] = useState(false);
  const [filter, setFilter] = useState('');

  useEffect(() => {
    if (!month) {
      return;
    }
    const selected = dayjs(month);
    setLoading(true);
    fetchReport(selected.year(), selected.month() + 1)
      .then(setReport)
      .finally(() => setLoading(false));
  }, [month, fetchReport]);

  const handleMonthChange = (value: DateValue) => {
    setMonth(value);
  };

  const days = useMemo(() => report?.days ?? [], [report]);

  const rows = useMemo(() => {
    const allRows = report?.rows ?? [];
    const terms = filter.split(';').map((t) => t.trim().toLowerCase()).filter(Boolean);
    if (terms.length === 0) return allRows;
    return allRows.filter((r) =>
      terms.some(
        (q) =>
          r.primary?.toLowerCase().includes(q) ||
          r.secondary?.toLowerCase().includes(q) ||
          r.key?.toLowerCase().includes(q),
      ),
    );
  }, [report, filter]);
  const weekendDays = useMemo(() => {
    if (!report) {
      return new Set<number>();
    }
    const weekends = new Set<number>();
    days.forEach((day) => {
      const date = dayjs(new Date(report.year, report.month - 1, day));
      const dow = date.day();
      if (dow === 0 || dow === 6) {
        weekends.add(day);
      }
    });
    return weekends;
  }, [days, report]);

  const exportToExcel = async () => {
    if (!report || rows.length === 0) return;

    const workbook = new Workbook();
    const worksheet = workbook.addWorksheet('Activity', {
      views: [{ state: 'frozen', xSplit: 2, ySplit: 1 }],
    });

    const columns = [
      { header: 'Primary', key: 'primary', width: 24 },
      { header: 'Secondary', key: 'secondary', width: 24 },
      ...days.map((day) => ({ header: String(day), key: `day-${day}`, width: 6 })),
      { header: 'Total', key: 'total', width: 8 },
    ];

    worksheet.columns = columns;

    rows.forEach((row) => {
      const entry: Record<string, number | string> = {
        primary: row.primary,
        secondary: row.secondary ?? '',
        total: row.total,
      };
      days.forEach((day) => {
        entry[`day-${day}`] = row.daily?.[day] ?? 0;
      });
      worksheet.addRow(entry);
    });

    const headerRow = worksheet.getRow(1);
    headerRow.font = { bold: true };
    headerRow.alignment = { horizontal: 'center' };
    headerRow.eachCell((cell) => {
      cell.fill = {
        type: 'pattern',
        pattern: 'solid',
        fgColor: { argb: 'FFE9ECEF' },
      };
      cell.border = {
        bottom: { style: 'thin', color: { argb: 'FFCCCCCC' } },
      };
    });

    const blendColor = (value: number) => {
      if (value <= 0) return null;
      const base = { r: 64, g: 192, b: 87 };
      const intensity = Math.min(0.8, 0.2 + value / 20);
      const r = Math.round(255 - (255 - base.r) * intensity);
      const g = Math.round(255 - (255 - base.g) * intensity);
      const b = Math.round(255 - (255 - base.b) * intensity);
      const hex = ((1 << 24) + (r << 16) + (g << 8) + b).toString(16).slice(1).toUpperCase();
      return `FF${hex}`;
    };

    worksheet.eachRow((sheetRow, rowNumber) => {
      if (rowNumber === 1) return;
      sheetRow.getCell('A').font = { bold: true };
      days.forEach((day, index) => {
        const cell = sheetRow.getCell(index + 3);
        const value = Number(cell.value) || 0;
        if (value > 0) {
          const color = blendColor(value);
          if (color) {
            cell.fill = {
              type: 'pattern',
              pattern: 'solid',
              fgColor: { argb: color },
            };
          }
        } else {
          cell.value = '';
        }
      });
      const totalCell = sheetRow.getCell(columns.length);
      totalCell.font = { bold: true };
    });

    const buffer = await workbook.xlsx.writeBuffer();
    const blob = new Blob([buffer], {
      type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
    });
    const label = dayjs(month).format('YYYY-MM');
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = `${downloadPrefix}-${label}.xlsx`;
    link.click();
    URL.revokeObjectURL(url);
  };

  return (
    <Card withBorder>
      <Text fw={600} mb="sm">
        {title}
      </Text>
      <Group justify="space-between" align="flex-end" mb="md" wrap="wrap" gap="sm">
        <Group align="flex-end" gap="sm" wrap="wrap">
          <MonthPickerInput label="Select month" value={month} onChange={handleMonthChange} maxDate={new Date()} />
          <TextInput
            label="Filter"
            placeholder="name or key…"
            leftSection={<IconSearch size={14} />}
            value={filter}
            onChange={(e) => setFilter(e.currentTarget.value)}
            style={{ width: 200 }}
          />
        </Group>
        <Button disabled={!report || rows.length === 0} onClick={exportToExcel}>
          Download Excel
        </Button>
      </Group>
      {loading && <Loader />}
      {report && rows.length > 0 ? (
        <div
          style={{
            maxHeight: height,
            maxWidth: '100%',
            overflowX: 'auto',
            overflowY: 'auto',
          }}
        >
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
                  Entry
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
              {rows.map((row) => (
                <Table.Tr key={row.key}>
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
                      {row.primary}
                    </Text>
                    {row.secondary ? (
                      <Text size="xs" c="dimmed">
                        {row.secondary}
                      </Text>
                    ) : null}
                  </Table.Td>
                  {days.map((day) => {
                    const value = row.daily?.[day] ?? 0;
                    const intensity = value === 0 ? 0 : Math.min(0.2 + value / 20, 0.8);
                    return (
                      <Table.Td
                        key={day}
                        style={{
                          fontSize: '0.8rem',
                          padding: '4px 6px',
                          backgroundColor: value ? `rgba(64, 192, 87, ${intensity})` : undefined,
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
                    {row.total}
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </div>
      ) : !loading ? (
        <Text c="dimmed">No data for selected month</Text>
      ) : null}
    </Card>
  );
}
