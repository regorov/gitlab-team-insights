import { useMemo, useState } from 'react';
import { Button, Card, Group, Stack, Text, Title } from '@mantine/core';
import { DatePickerInput } from '@mantine/dates';
import { IconDownload } from '@tabler/icons-react';
import dayjs from 'dayjs';
import { ConfluenceMatrixCard } from '../components/ConfluenceMatrixCard';
import { api } from '../api/client';

const DEFAULT_SINCE = new Date(2025, 9, 1); // 2025-10-01
const DEFAULT_UNTIL = new Date();

export default function ReportsConfluencePage() {
  const [since, setSince] = useState<Date | null>(DEFAULT_SINCE);
  const [until, setUntil] = useState<Date | null>(DEFAULT_UNTIL);

  const { downloadHref, downloadName, disabled } = useMemo(() => {
    if (!since || !until) {
      return { downloadHref: '#', downloadName: undefined, disabled: true };
    }
    const sinceStr = dayjs(since).format('YYYY-MM-DD');
    const untilStr = dayjs(until).format('YYYY-MM-DD');
    return {
      downloadHref: api.confluenceExportUrl(sinceStr, untilStr),
      downloadName: `confluence-activity-${sinceStr}_${untilStr}.json`,
      disabled: false,
    };
  }, [since, until]);

  return (
    <Stack>
      <Card withBorder>
        <Stack gap="xs">
          <Title order={4}>Export Confluence activity (JSON)</Title>
          <Text size="sm" c="dimmed">
            Download Confluence page/blog create and update events in the selected range as a single
            JSON file, ready for AI processing.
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
        </Stack>
      </Card>
      <ConfluenceMatrixCard />
    </Stack>
  );
}
