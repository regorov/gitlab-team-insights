import { useEffect, useMemo, useState } from 'react';
import { Button, Card, Group, Loader, ScrollArea, Table, Text } from '@mantine/core';
import { MonthPickerInput } from '@mantine/dates';
import dayjs from 'dayjs';
import { api } from '../api/client';
import { CommitReport } from '../types';
import { Workbook } from 'exceljs';

export default function ReportsPage() {
  const [month, setMonth] = useState<Date>(new Date());
  const [report, setReport] = useState<CommitReport | null>(null);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    if (!month) {
      return;
    }
    const selected = dayjs(month);
    setLoading(true);
    api
      .getCommitReport(selected.year(), selected.month() + 1)
      .then((response) => setReport(response))
      .finally(() => setLoading(false));
  }, [month]);

  const days = useMemo(() => report?.days ?? [], [report]);
  const rows = useMemo(() => report?.rows ?? [], [report]);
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
    const worksheet = workbook.addWorksheet('Commits', {
      views: [{ state: 'frozen', xSplit: 2, ySplit: 1 }],
    });

    const columns = [
      { header: 'Name', key: 'name', width: 24 },
      { header: 'Username', key: 'username', width: 24 },
      ...days.map((day) => ({ header: String(day), key: `day-${day}`, width: 6 })),
      { header: 'Total', key: 'total', width: 8 },
    ];

    worksheet.columns = columns;

    rows.forEach((row) => {
      const entry: Record<string, number | string> = {
        name: row.name || '',
        username: row.username || '',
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
    link.download = `commit-report-${label}.xlsx`;
    link.click();
    URL.revokeObjectURL(url);
  };

  return (
    <Card withBorder>
      <Text fw={600} mb="sm">
        Commits calendar
      </Text>
      <Group justify="space-between" align="flex-end" mb="md">
        <MonthPickerInput label="Select month" value={month} onChange={setMonth} maxDate={new Date()} />
        <Button disabled={!report || rows.length === 0} onClick={exportToExcel}>
          Download Excel
        </Button>
      </Group>
      {loading && <Loader />}
      {report && rows.length > 0 ? (
        <ScrollArea h={400} maw="100%" styles={{ viewport: { overflow: 'auto' } }}>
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
                  Person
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
                    <Text size="xs" c="dimmed">
                      {row.username}
                    </Text>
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
                          backgroundColor: value
                            ? `rgba(64, 192, 87, ${intensity})`
                            : undefined,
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
        </ScrollArea>
      ) : !loading ? (
        <Text c="dimmed">No data for selected month</Text>
      ) : null}
    </Card>
  );
}
