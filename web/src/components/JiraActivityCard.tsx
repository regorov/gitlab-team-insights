import { useEffect, useMemo, useState } from 'react';
import { Card, Group, Loader, ScrollArea, Table, Text, Badge, Stack } from '@mantine/core';
import { MonthPickerInput } from '@mantine/dates';
import dayjs from 'dayjs';
import { api } from '../api/client';
import { JiraActivityEvent, JiraActivityResponse } from '../types';

type JiraActivityCardProps = {
  personKey: string;
};

export function JiraActivityCard({ personKey }: JiraActivityCardProps) {
  const [month, setMonth] = useState<Date | null>(new Date());
  const [data, setData] = useState<JiraActivityResponse | null>(null);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    if (!month) {
      return;
    }
    const start = dayjs(month).startOf('month').format('YYYY-MM-DD');
    const end = dayjs(month).endOf('month').format('YYYY-MM-DD');
    setLoading(true);
    api
      .getJiraActivity(personKey, start, end)
      .then(setData)
      .finally(() => setLoading(false));
  }, [month, personKey]);

  const groupedEvents = useMemo(() => {
    const events = data?.events ?? [];
    if (events.length === 0) {
      return [];
    }
    const byDay: Record<string, JiraActivityEvent[]> = {};
    events.forEach((event) => {
      const key = dayjs(event.occurredAt).format('YYYY-MM-DD');
      if (!byDay[key]) {
        byDay[key] = [];
      }
      byDay[key].push(event);
    });
    return Object.entries(byDay)
      .map(([date, events]) => ({ date, events: events.sort((a, b) => a.occurredAt.localeCompare(b.occurredAt)) }))
      .sort((a, b) => a.date.localeCompare(b.date));
  }, [data]);

  const totalEvents = data?.summary.total ?? 0;
  const byType = data?.summary.byType ?? {};

  return (
    <Card withBorder>
      <Group justify="space-between" mb="md">
        <div>
          <Text fw={600}>Jira activity</Text>
          <Text size="sm" c="dimmed">
            История задач, комментариев, worklog и изменений
          </Text>
        </div>
        <MonthPickerInput label="Месяц" value={month} onChange={setMonth} maxDate={new Date()} />
      </Group>
      {loading && <Loader size="sm" />}
      {!loading && totalEvents === 0 && <Text c="dimmed">Активности за выбранный период нет</Text>}
      {totalEvents > 0 && (
        <Stack gap="xs" mb="sm">
          <Group gap="sm">
            <Badge color="blue" variant="light">
              Всего событий: {totalEvents}
            </Badge>
            {Object.entries(byType).map(([type, count]) => (
              <Badge key={type} variant="outline" color="gray">
                {type}: {count}
              </Badge>
            ))}
          </Group>
        </Stack>
      )}
      {totalEvents > 0 && (
        <ScrollArea h={360}>
          <Table striped highlightOnHover withTableBorder>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>Дата</Table.Th>
                <Table.Th>Тип</Table.Th>
                <Table.Th>Задача</Table.Th>
                <Table.Th>Проект</Table.Th>
                <Table.Th>Детали</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {groupedEvents.map((group) =>
                group.events.map((event, idx) => (
                  <Table.Tr key={`${group.date}-${idx}-${event.activityType}`}>
                    <Table.Td>
                      <Text size="sm">{dayjs(event.occurredAt).format('DD MMM YYYY HH:mm')}</Text>
                    </Table.Td>
                    <Table.Td>
                      <Badge color="grape" variant="light">
                        {event.activityType}
                      </Badge>
                    </Table.Td>
                    <Table.Td>
                      <Text size="sm" fw={500}>
                        {event.issueKey}
                      </Text>
                      {event.epicKey && (
                        <Text c="dimmed" size="xs">
                          Epic: {event.epicKey}
                        </Text>
                      )}
                    </Table.Td>
                    <Table.Td>
                      <Text size="sm">{event.projectKey}</Text>
                      {event.component && (
                        <Text size="xs" c="dimmed">
                          {event.component}
                        </Text>
                      )}
                    </Table.Td>
                    <Table.Td>
                      <Text size="sm">{event.details || '—'}</Text>
                    </Table.Td>
                  </Table.Tr>
                )),
              )}
            </Table.Tbody>
          </Table>
        </ScrollArea>
      )}
    </Card>
  );
}
