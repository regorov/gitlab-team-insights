import { useEffect, useState } from 'react';
import { useParams, Link } from 'react-router-dom';
import { Card, Group, Loader, Stack, Text, Anchor } from '@mantine/core';
import { api } from '../api/client';
import { PersonMetrics } from '../types';
import { PersonProjectMatrixCard } from '../components/PersonProjectMatrixCard';
import { JiraActivityCard } from '../components/JiraActivityCard';

export default function PersonDetailsPage() {
  const { personId } = useParams();
  const [person, setPerson] = useState<PersonMetrics | null>(null);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    setLoading(true);
    api
      .getPeople()
      .then((people) => people.find((item) => item.personKey === personId) ?? null)
      .then(setPerson)
      .finally(() => setLoading(false));
  }, [personId]);

  if (loading) {
    return <Loader />;
  }

  if (!person) {
    return (
      <Card>
        <Text>No data for this person.</Text>
        <Anchor component={Link} to="/people">
          Back to list
        </Anchor>
      </Card>
    );
  }

  return (
    <Stack gap="md">
      <Group justify="space-between">
        <Text fw={600} size="lg">
          {person.name || person.username}
        </Text>
        <Anchor component={Link} to="/people">
          Back to list
        </Anchor>
      </Group>
      <Card withBorder>
        <Stack gap={4}>
          <Text>Email: {person.email || person.username || '—'}</Text>
          <Text>Commits: {person.totalCommits}</Text>
          <Text>MRs opened: {person.openedMergeRequests}</Text>
          <Text>MRs merged: {person.mergedMergeRequests}</Text>
          <Text>Comments: {person.comments}</Text>
        </Stack>
      </Card>
      <PersonProjectMatrixCard personKey={person.personKey} />
      <JiraActivityCard personKey={person.personKey} />
    </Stack>
  );
}
