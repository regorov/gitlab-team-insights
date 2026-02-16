import { useEffect, useMemo, useState } from 'react';
import { ActionIcon, Button, Group, Stack, Table, TextInput, Textarea, Title } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { IconEdit, IconTrash } from '@tabler/icons-react';
import { api } from '../api/client';
import type { Team } from '../types';

interface TeamFormState {
  id?: number;
  name: string;
  description: string;
}

const initialForm: TeamFormState = { name: '', description: '' };

export default function TeamsPage() {
  const [teams, setTeams] = useState<Team[] | null>(null);
  const [form, setForm] = useState<TeamFormState>(initialForm);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);

  const isEditing = useMemo(() => typeof form.id === 'number', [form.id]);

  useEffect(() => {
    setLoading(true);
    api
      .getTeams()
      .then(setTeams)
      .catch((error) => {
        notifications.show({ title: 'Teams', message: String(error), color: 'red' });
      })
      .finally(() => setLoading(false));
  }, []);

  const resetForm = () => setForm(initialForm);

  const handleSubmit = async () => {
    if (!form.name.trim()) {
      notifications.show({ title: 'Teams', message: 'Name is required', color: 'red' });
      return;
    }
    setSaving(true);
    try {
      if (isEditing && form.id) {
        const updated = await api.updateTeam(form.id, { name: form.name, description: form.description });
        setTeams((prev) => prev.map((team) => (team.id === updated.id ? updated : team)));
        notifications.show({ title: 'Teams', message: 'Team updated', color: 'green' });
      } else {
        const created = await api.createTeam({ name: form.name, description: form.description });
        setTeams((prev) => [...prev, created].sort((a, b) => a.name.localeCompare(b.name)));
        notifications.show({ title: 'Teams', message: 'Team created', color: 'green' });
      }
      resetForm();
    } catch (error) {
      notifications.show({ title: 'Teams', message: String(error), color: 'red' });
    } finally {
      setSaving(false);
    }
  };

  const handleEdit = (team: Team) => {
    setForm({ id: team.id, name: team.name, description: team.description });
  };

  const handleDelete = async (team: Team) => {
    if (!confirm(`Delete team "${team.name}"?`)) {
      return;
    }
    try {
      await api.deleteTeam(team.id);
      setTeams((prev) => prev.filter((t) => t.id !== team.id));
      notifications.show({ title: 'Teams', message: 'Team deleted', color: 'green' });
      if (form.id === team.id) {
        resetForm();
      }
    } catch (error) {
      notifications.show({ title: 'Teams', message: String(error), color: 'red' });
    }
  };

  return (
    <Stack>
      <Title order={3}>Teams</Title>
      <Group align="flex-end">
        <TextInput
          label="Name"
          placeholder="Team name"
          value={form.name}
          onChange={(event) => {
            const value = event.currentTarget.value;
            setForm((prev) => ({ ...prev, name: value }));
          }}
        />
        <Textarea
          label="Description"
          placeholder="Optional"
          value={form.description}
          onChange={(event) => {
            const value = event.currentTarget.value;
            setForm((prev) => ({ ...prev, description: value }));
          }}
          minRows={1}
          autosize
        />
        <Button onClick={handleSubmit} loading={saving}>
          {isEditing ? 'Update team' : 'Add team'}
        </Button>
        {isEditing && (
          <Button variant="default" onClick={resetForm}>
            Cancel
          </Button>
        )}
      </Group>
      <Table striped highlightOnHover withTableBorder>
        <Table.Thead>
          <Table.Tr>
            <Table.Th>Name</Table.Th>
            <Table.Th>Description</Table.Th>
            <Table.Th>Last update</Table.Th>
            <Table.Th>Actions</Table.Th>
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody>
          {(teams ?? []).map((team) => (
            <Table.Tr key={team.id}>
              <Table.Td>{team.name}</Table.Td>
              <Table.Td>{team.description || '—'}</Table.Td>
              <Table.Td>{new Date(team.updatedAt).toLocaleString()}</Table.Td>
              <Table.Td>
                <Group gap="xs">
                  <ActionIcon variant="subtle" onClick={() => handleEdit(team)}>
                    <IconEdit size={16} />
                  </ActionIcon>
                  <ActionIcon variant="subtle" color="red" onClick={() => handleDelete(team)}>
                    <IconTrash size={16} />
                  </ActionIcon>
                </Group>
              </Table.Td>
            </Table.Tr>
          ))}
          {!loading && (teams ?? []).length === 0 && (
            <Table.Tr>
              <Table.Td colSpan={4}>No teams yet</Table.Td>
            </Table.Tr>
          )}
        </Table.Tbody>
      </Table>
    </Stack>
  );
}
