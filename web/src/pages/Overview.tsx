import { useEffect, useState } from 'react';
import { Button, Grid, Group, Loader, SegmentedControl, Table, Text, rem } from '@mantine/core';
import { IconArrowRight } from '@tabler/icons-react';
import ActivityChart from '../components/ActivityChart';
import KpiCard from '../components/KpiCard';
import { api } from '../api/client';
import { OverviewResponse } from '../types';
import { Link } from 'react-router-dom';

const ranges = [
  { label: '7d', value: '7' },
  { label: '30d', value: '30' },
  { label: '90d', value: '90' },
];

export default function OverviewPage() {
  const [range, setRange] = useState('30');
  const [data, setData] = useState<OverviewResponse | null>(null);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    setLoading(true);
    api
      .getOverview(Number(range))
      .then((response) => setData(response))
      .finally(() => setLoading(false));
  }, [range]);

  return (
    <div>
      <Group mb="md" justify="space-between">
        <Text fw={600} size="xl">
          Overview
        </Text>
        <SegmentedControl data={ranges} value={range} onChange={setRange} />
      </Group>
      {loading && !data && <Loader />}
      {data && (
        <>
          <Grid mb="md">
            <Grid.Col span={{ base: 12, md: 3 }}>
              <KpiCard label="Commits" value={data.summary.totalCommits} />
            </Grid.Col>
            <Grid.Col span={{ base: 12, md: 3 }}>
              <KpiCard label="Merge requests" value={data.summary.totalMergeRequests} />
            </Grid.Col>
            <Grid.Col span={{ base: 12, md: 3 }}>
              <KpiCard label="Active people" value={data.summary.activePeople} />
            </Grid.Col>
            <Grid.Col span={{ base: 12, md: 3 }}>
              <KpiCard label="Active projects" value={data.summary.activeProjects} />
            </Grid.Col>
          </Grid>
          <ActivityChart data={data.activities ?? []} />
          <Text fw={600} size="lg" mt="xl" mb="sm">
            Top contributors
          </Text>
          <Table striped withTableBorder withColumnBorders>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>Name</Table.Th>
                <Table.Th>Commits</Table.Th>
                <Table.Th>MRs opened</Table.Th>
                <Table.Th>MRs merged</Table.Th>
                <Table.Th>Comments</Table.Th>
                <Table.Th></Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {(data.topPeople ?? []).map((person) => (
                <Table.Tr key={person.personKey}>
                  <Table.Td>
                    <Group gap="xs">
                      <Text fw={500}>{person.name || person.username}</Text>
                      <Text c="dimmed" size="sm">
                        {person.username}
                      </Text>
                    </Group>
                  </Table.Td>
                  <Table.Td>{person.totalCommits}</Table.Td>
                  <Table.Td>{person.openedMergeRequests}</Table.Td>
                  <Table.Td>{person.mergedMergeRequests}</Table.Td>
                  <Table.Td>{person.comments}</Table.Td>
                  <Table.Td>
                    <Button
                      size="xs"
                      component={Link}
                      to={`/people/${encodeURIComponent(person.personKey)}`}
                      rightSection={<IconArrowRight style={{ width: rem(14) }} />}
                    >
                      Details
                    </Button>
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </>
      )}
    </div>
  );
}
