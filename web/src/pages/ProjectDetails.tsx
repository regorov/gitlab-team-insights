import { useEffect, useState } from 'react';
import { useParams, Link } from 'react-router-dom';
import { Card, Group, Loader, Stack, Text, Anchor } from '@mantine/core';
import { api } from '../api/client';
import { ProjectMetrics } from '../types';
import { CommitCalendarCard } from '../components/CommitCalendarCard';

export default function ProjectDetailsPage() {
  const { projectId } = useParams();
  const [project, setProject] = useState<ProjectMetrics | null>(null);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    setLoading(true);
    api
      .getProjects()
      .then((projects) => projects.find((item) => String(item.projectId) === projectId) ?? null)
      .then(setProject)
      .finally(() => setLoading(false));
  }, [projectId]);

  if (loading) {
    return <Loader />;
  }

  if (!project) {
    return (
      <Card>
        <Text>No data for this project.</Text>
        <Anchor component={Link} to="/projects">
          Back to list
        </Anchor>
      </Card>
    );
  }

  return (
    <Stack gap="md">
      <Group justify="space-between">
        <Text fw={600} size="lg">
          {project.name}
        </Text>
        <Anchor component={Link} to="/projects">
          Back to list
        </Anchor>
      </Group>
      <Card withBorder>
        <Stack gap={4}>
          <Text>Commits: {project.totalCommits}</Text>
          <Text>MRs opened: {project.openedMergeRequests}</Text>
          <Text>MRs merged: {project.mergedMergeRequests}</Text>
          <Text>Last activity: {project.lastActivity?.toString()}</Text>
        </Stack>
      </Card>
      <CommitCalendarCard projectId={project.projectId} title="Commits calendar for this project" />
    </Stack>
  );
}
