import { useEffect, useMemo, useState } from 'react';
import { Anchor, Button, Group, Loader, Select, Table, TextInput } from '@mantine/core';
import { Link } from 'react-router-dom';
import { api, API_BASE_URL } from '../api/client';
import { ProjectMetrics } from '../types';

const sortOptions = [
  { label: 'Commits', value: 'commits' },
  { label: 'Merge requests', value: 'mrs' },
];

export default function ProjectsPage() {
  const [projects, setProjects] = useState<ProjectMetrics[] | null>(null);
  const [search, setSearch] = useState('');
  const [sort, setSort] = useState('commits');
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    setLoading(true);
    api
      .getProjects()
      .then((response) => setProjects(response))
      .finally(() => setLoading(false));
  }, []);

  const filtered = useMemo(() => {
    return [...(projects ?? [])]
      .filter((project) => project.name?.toLowerCase().includes(search.toLowerCase()))
      .sort((a, b) => {
        if (sort === 'mrs') {
          return b.mergedMergeRequests - a.mergedMergeRequests;
        }
        return b.totalCommits - a.totalCommits;
      });
  }, [projects, search, sort]);

  return (
    <div>
      <Group justify="space-between" mb="md">
        <TextInput placeholder="Search project" value={search} onChange={(event) => setSearch(event.currentTarget.value)} />
        <Group>
          <Select data={sortOptions} value={sort} onChange={(value) => value && setSort(value)} />
          <Button component="a" href={`${API_BASE_URL}/export/projects`} target="_blank" rel="noreferrer">
            Export CSV
          </Button>
        </Group>
      </Group>
      {loading && <Loader />}
      <Table striped highlightOnHover>
        <Table.Thead>
          <Table.Tr>
            <Table.Th>Name</Table.Th>
            <Table.Th>Commits</Table.Th>
            <Table.Th>MRs opened</Table.Th>
            <Table.Th>MRs merged</Table.Th>
            <Table.Th>Actions</Table.Th>
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody>
          {(filtered ?? []).map((project) => (
            <Table.Tr key={project.projectId}>
              <Table.Td>{project.name}</Table.Td>
              <Table.Td>{project.totalCommits}</Table.Td>
              <Table.Td>{project.openedMergeRequests}</Table.Td>
              <Table.Td>{project.mergedMergeRequests}</Table.Td>
              <Table.Td>
                <Anchor component={Link} to={`/projects/${project.projectId}`}>
                  Details
                </Anchor>
              </Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
    </div>
  );
}
