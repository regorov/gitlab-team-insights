import { Card, Group, Text } from '@mantine/core';

interface Props {
  label: string;
  value: string | number;
  hint?: string;
}

export default function KpiCard({ label, value, hint }: Props) {
  return (
    <Card withBorder padding="md">
      <Text size="sm" c="dimmed">
        {label}
      </Text>
      <Group align="baseline" gap="xs">
        <Text size="xl" fw={600}>
          {value}
        </Text>
        {hint && (
          <Text size="sm" c="dimmed">
            {hint}
          </Text>
        )}
      </Group>
    </Card>
  );
}
