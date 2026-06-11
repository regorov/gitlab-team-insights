import { useMemo, useState } from 'react';
import { Button, Card, Checkbox, Group, Stack, Text, Title } from '@mantine/core';
import { DatePickerInput } from '@mantine/dates';
import { IconDownload } from '@tabler/icons-react';
import dayjs from 'dayjs';
import { JiraMatrixCard } from '../components/JiraMatrixCard';
import { api } from '../api/client';

const DEFAULT_SINCE = new Date(2025, 9, 1); // 2025-10-01
const DEFAULT_UNTIL = new Date();

const EVENT_TYPE_OPTIONS: { value: string; label: string }[] = [
  { value: 'created', label: 'Issue created' },
  { value: 'comment', label: 'Comments' },
  { value: 'worklog', label: 'Worklogs' },
  { value: 'change', label: 'Field changes (status, assignee, etc.)' },
];

export default function ReportsJiraPage() {
  const [since, setSince] = useState<Date | null>(DEFAULT_SINCE);
  const [until, setUntil] = useState<Date | null>(DEFAULT_UNTIL);
  const [includeRaw, setIncludeRaw] = useState(false);
  const [includeDescription, setIncludeDescription] = useState(false);
  const [eventTypes, setEventTypes] = useState<string[]>(
    EVENT_TYPE_OPTIONS.map((option) => option.value),
  );

  const { downloadHref, downloadName, disabled } = useMemo(() => {
    if (!since || !until) {
      return { downloadHref: '#', downloadName: undefined, disabled: true };
    }
    const sinceStr = dayjs(since).format('YYYY-MM-DD');
    const untilStr = dayjs(until).format('YYYY-MM-DD');
    return {
      downloadHref: api.jiraExportUrl(sinceStr, untilStr, {
        includeRaw,
        includeDescription,
        eventTypes,
      }),
      downloadName: `jira-activity-${sinceStr}_${untilStr}.json`,
      disabled: false,
    };
  }, [since, until, includeRaw, includeDescription, eventTypes]);

  const toggleEventType = (value: string, checked: boolean) => {
    setEventTypes((prev) => {
      if (checked) {
        return prev.includes(value) ? prev : [...prev, value];
      }
      return prev.filter((v) => v !== value);
    });
  };

  return (
    <Stack>
      <Card withBorder>
        <Stack gap="xs">
          <Title order={4}>Export Jira activity (JSON)</Title>
          <Text size="sm" c="dimmed">
            Download Jira issues and events in the selected range as a single JSON file. Tune the
            checkboxes to control file size for AI processing.
          </Text>
          <Group align="flex-end" wrap="wrap">
            <DatePickerInput
              label="From"
              value={since}
              onChange={setSince}
              valueFormat="YYYY-MM-DD"
              maxDate={until ?? undefined}
              w={180}
            />
            <DatePickerInput
              label="To"
              value={until}
              onChange={setUntil}
              valueFormat="YYYY-MM-DD"
              minDate={since ?? undefined}
              w={180}
            />
            <Button
              component="a"
              href={downloadHref}
              download={downloadName}
              leftSection={<IconDownload size={16} />}
              disabled={disabled}
            >
              Download JSON
            </Button>
          </Group>

          <Stack gap={4} mt="sm">
            <Text size="sm" fw={500}>
              Issue payload
            </Text>
            <Checkbox
              label={
                <Text size="sm">
                  Include issue description{' '}
                  <Text component="span" size="xs" c="dimmed">
                    (free-text body of each issue)
                  </Text>
                </Text>
              }
              checked={includeDescription}
              onChange={(event) => setIncludeDescription(event.currentTarget.checked)}
            />
            <Checkbox
              label={
                <Text size="sm">
                  Include raw Jira issue JSON{' '}
                  <Text component="span" size="xs" c="dimmed">
                    (full description, comments, custom fields — adds ~10–50 KB per issue)
                  </Text>
                </Text>
              }
              checked={includeRaw}
              onChange={(event) => setIncludeRaw(event.currentTarget.checked)}
            />
          </Stack>

          <Stack gap={4} mt="xs">
            <Text size="sm" fw={500}>
              Event types
            </Text>
            <Group gap="lg" wrap="wrap">
              {EVENT_TYPE_OPTIONS.map((option) => (
                <Checkbox
                  key={option.value}
                  label={option.label}
                  checked={eventTypes.includes(option.value)}
                  onChange={(event) =>
                    toggleEventType(option.value, event.currentTarget.checked)
                  }
                />
              ))}
            </Group>
            <Text size="xs" c="dimmed">
              Unchecking event types removes them entirely from the events array; issues with no
              remaining events are also dropped.
            </Text>
          </Stack>
        </Stack>
      </Card>
      <JiraMatrixCard />
    </Stack>
  );
}
