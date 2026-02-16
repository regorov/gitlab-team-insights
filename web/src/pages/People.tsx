import { useCallback, useEffect, useMemo, useState } from 'react';
import { Anchor, Button, Group, Loader, Select, Stack, Switch, Table, Text, TextInput } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { Link } from 'react-router-dom';
import { api, API_BASE_URL } from '../api/client';
import { PersonMetrics, Team } from '../types';

const sortOptions = [
  { label: 'Commits', value: 'commits' },
  { label: 'Merge requests', value: 'mrs' },
];

export default function PeoplePage() {
  const [people, setPeople] = useState<PersonMetrics[] | null>(null);
  const [teams, setTeams] = useState<Team[]>([]);
  const [assigning, setAssigning] = useState<Record<string, boolean>>({});
  const [search, setSearch] = useState('');
  const [sort, setSort] = useState('commits');
  const [loading, setLoading] = useState(false);
  const [visibilityToggles, setVisibilityToggles] = useState<Record<string, boolean>>({});

  const fetchPeople = useCallback(
    async (silent = false) => {
      if (!silent) {
        setLoading(true);
      }
      try {
        const response = await api.getPeople();
        setPeople(response);
      } catch (error) {
        notifications.show({ title: 'People', message: String(error), color: 'red' });
      } finally {
        if (!silent) {
          setLoading(false);
        }
      }
    },
    [],
  );

  useEffect(() => {
    void fetchPeople();
  }, [fetchPeople]);

  useEffect(() => {
    api.getTeams().then(setTeams);
  }, []);

  const teamOptions = useMemo(() => [{ value: '', label: 'Unassigned' }, ...teams.map((team) => ({ value: String(team.id), label: team.name }))], [teams]);

  const filtered = useMemo(() => {
    const query = search.toLowerCase();
    return [...(people ?? [])]
      .filter((person) => {
        const haystacks = [person.name, person.username, person.email].filter(Boolean).map((value) => value!.toLowerCase());
        return haystacks.some((value) => value.includes(query));
      })
      .sort((a, b) => {
        if (sort === 'mrs') {
          return b.mergedMergeRequests - a.mergedMergeRequests;
        }
        return b.totalCommits - a.totalCommits;
      });
  }, [people, search, sort]);

  const handleAssignTeam = async (person: PersonMetrics, value: string | null) => {
    const teamId = value ? Number(value) : undefined;
    setAssigning((prev) => ({ ...prev, [person.personKey]: true }));
    try {
      await api.assignTeam(person.personKey, teamId);
      const selectedLabel = value ? teamOptions.find((option) => option.value === value)?.label ?? '' : '';
      setPeople((prev) =>
        prev?.map((p) =>
          p.personKey === person.personKey ? { ...p, teamId: teamId ?? undefined, teamName: selectedLabel } : p,
        ) || null,
      );
      notifications.show({ title: 'People', message: 'Team updated', color: 'green' });
      await fetchPeople(true);
    } catch (error) {
      notifications.show({ title: 'People', message: String(error), color: 'red' });
    } finally {
      setAssigning((prev) => ({ ...prev, [person.personKey]: false }));
    }
  };

  const handleToggleHidden = async (person: PersonMetrics, hidden: boolean) => {
    setVisibilityToggles((prev) => ({ ...prev, [person.personKey]: true }));
    try {
      await api.setPersonHidden(person.personKey, hidden);
      setPeople((prev) =>
        prev?.map((p) => (p.personKey === person.personKey ? { ...p, hidden } : p)) || null,
      );
      notifications.show({ title: 'People', message: hidden ? 'Person hidden' : 'Person made visible', color: hidden ? 'yellow' : 'green' });
    } catch (error) {
      notifications.show({ title: 'People', message: String(error), color: 'red' });
    } finally {
      setVisibilityToggles((prev) => ({ ...prev, [person.personKey]: false }));
    }
  };

  return (
    <div>
      <Group justify="space-between" mb="md">
        <TextInput placeholder="Search user" value={search} onChange={(event) => setSearch(event.currentTarget.value)} />
        <Group>
          <Select data={sortOptions} value={sort} onChange={(value) => value && setSort(value)} />
          <Button component="a" href={`${API_BASE_URL}/export/people`} target="_blank" rel="noreferrer">
            Export CSV
          </Button>
        </Group>
      </Group>
      {loading && <Loader />}
      <Table striped highlightOnHover>
        <Table.Thead>
          <Table.Tr>
            <Table.Th>Name</Table.Th>
            <Table.Th>Email</Table.Th>
            <Table.Th>Commits</Table.Th>
            <Table.Th>MRs opened</Table.Th>
            <Table.Th>MRs merged</Table.Th>
            <Table.Th>Comments</Table.Th>
            <Table.Th>Team</Table.Th>
            <Table.Th>Hidden</Table.Th>
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody>
          {(filtered ?? []).map((person) => (
            <Table.Tr key={person.personKey}>
              <Table.Td>
                <Anchor component={Link} to={`/people/${encodeURIComponent(person.personKey)}`}>
                  {person.name || person.username}
                </Anchor>
              </Table.Td>
              <Table.Td>{person.email || person.username || '—'}</Table.Td>
              <Table.Td>{person.totalCommits}</Table.Td>
              <Table.Td>{person.openedMergeRequests}</Table.Td>
              <Table.Td>{person.mergedMergeRequests}</Table.Td>
              <Table.Td>{person.comments}</Table.Td>
              <Table.Td>
                <Stack gap={4}>
                  <Text size="sm" c="dimmed">
                    {person.teamName || 'Unassigned'}
                  </Text>
                  <Select
                    data={teamOptions}
                    value={person.teamId ? String(person.teamId) : ''}
                    placeholder="Assign team"
                    size="xs"
                    onChange={(val) => handleAssignTeam(person, val)}
                    disabled={!!assigning[person.personKey]}
                  />
                </Stack>
              </Table.Td>
              <Table.Td>
                <Switch
                  size="xs"
                  checked={!!person.hidden}
                  onChange={(event) => handleToggleHidden(person, event.currentTarget.checked)}
                  disabled={!!visibilityToggles[person.personKey]}
                />
              </Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
    </div>
  );
}
